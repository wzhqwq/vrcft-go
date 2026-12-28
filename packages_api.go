package main

import (
	"context"
	"crypto/rand"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

type CurrentPackage struct {
	Repository         string   `json:"repository,omitempty"`
	Version            string   `json:"version"`
	Publisher          string   `json:"publisher"`
	SupportsRestricted bool     `json:"supportsRestricted"`
	LoopbackUDP        uint16   `json:"loopbackUDP"`
	Capabilities       []string `json:"capabilities"`
	Grant              string   `json:"grant"`
	Enabled            bool     `json:"enabled"`
}

type PackagePreview struct {
	Repository         string          `json:"repository,omitempty"`
	Current            *CurrentPackage `json:"current,omitempty"`
	SupportsRestricted bool            `json:"supportsRestricted,omitempty"`
	LoopbackUDP        uint16          `json:"loopbackUDP,omitempty"`
	Token              string          `json:"token,omitempty"`
	ID                 string          `json:"id,omitempty"`
	Name               string          `json:"name,omitempty"`
	Version            string          `json:"version,omitempty"`
	Publisher          string          `json:"publisher,omitempty"`
	Digest             string          `json:"digest,omitempty"`
	Capabilities       []string        `json:"capabilities,omitempty"`
	Issue              string          `json:"issue,omitempty"`
}

type packageSelection struct {
	reviewedPort            uint16
	repository              string
	instance                string
	restricted              bool
	id, path, digest, token string
	generation              uint64
}

func (s packageSelection) cleanup() {
	if s.repository != "" {
		_ = os.Remove(s.path)
	}
}

type packagePicker struct {
	repository pluginpackage.Repository
	releases   map[string]pluginpackage.Release
	generation uint64
	mu         sync.Mutex
	pending    packageSelection
	choose     func(context.Context) (string, error)
}

func choosePackage(ctx context.Context) (string, error) {
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{Filters: []runtime.FileFilter{{DisplayName: "ZIP", Pattern: "*.zip"}}})
}

// PreviewPackage retains the selected path only in the current host session.
func (api *PluginsAPI) PreviewPackage() PackagePreview {
	picker := &api.packages
	if !picker.mu.TryLock() {
		return PackagePreview{Issue: "busy"}
	}
	defer picker.mu.Unlock()
	picker.pending.cleanup()
	picker.pending = packageSelection{}
	api.mu.Lock()
	session, generation, backend := api.session, api.generation, api.backend
	available := api.accepting && !api.closed
	api.mu.Unlock()
	if !available || session == nil || backend == nil {
		return PackagePreview{Issue: "busy"}
	}
	choose := picker.choose
	if choose == nil {
		choose = choosePackage
	}
	path, err := choose(session)
	if err != nil || session.Err() != nil {
		return PackagePreview{Issue: "busy"}
	}
	if path == "" {
		return PackagePreview{}
	}
	result, err := pluginpackage.Inspect(path)
	if err != nil {
		return PackagePreview{Issue: "invalid"}
	}
	return picker.review(backend, generation, path, "", result)
}

func (picker *packagePicker) review(backend pluginsBackend, generation uint64, path, repository string, result pluginpackage.Preview) PackagePreview {
	m := result.Manifest
	if validatePublicPluginID(m.ID) != nil || !validPublicText(m.Version, maxPublicPluginVersionBytes) {
		return PackagePreview{Issue: "invalid"}
	}
	if m.ID == "steamlink" || m.ID == "pico-connect" {
		return PackagePreview{Issue: "conflict"}
	}
	selection := packageSelection{id: m.ID, path: path, digest: result.Digest, token: rand.Text(), generation: generation, restricted: result.Metadata.Mode == "restricted"}
	preview := PackagePreview{SupportsRestricted: selection.restricted, LoopbackUDP: result.Metadata.UDPPort, Token: selection.token, ID: m.ID, Name: m.Name, Version: m.Version, Publisher: result.Metadata.Publisher, Digest: result.Digest, Capabilities: capabilityNames(m.Capabilities)}
	selection.repository = repository
	preview.Repository = repository
	if old, exists := findPluginSnapshot(backend.Plugins(), m.ID); exists {
		if old.PluginSource != "local" || old.NativeToken == "" || old.NativeUnavailable {
			return PackagePreview{Issue: "conflict"}
		}
		if old.PackageDigest == selection.digest {
			return PackagePreview{Issue: "identical"}
		}
		if m.Permissions != nil && m.Permissions.PortSetting != "" {
			config, ok := backend.PluginConfig(m.ID)
			port, valid := m.RestrictedPort(config.Data)
			if !ok || !valid {
				return PackagePreview{Issue: "conflict"}
			}
			preview.LoopbackUDP = port
		}
		selection.reviewedPort = preview.LoopbackUDP
		selection.instance = old.NativeToken
		grant := "none"
		if old.RestrictedAuthorized {
			grant = "restricted"
		} else if old.NativeAuthorized {
			grant = "native"
		}
		preview.Current = &CurrentPackage{Version: old.Version, Publisher: old.PackagePublisher, SupportsRestricted: old.SupportsRestricted, LoopbackUDP: old.LoopbackUDP, Capabilities: capabilityNames(old.Capabilities), Grant: grant, Enabled: old.Enabled}
		preview.Current.Repository = old.Repository
	}
	picker.pending = selection
	return preview
}

// InstallPackage consumes a single preview. No executable path or metadata
// supplied by the web view participates in the install.
func (api *PluginsAPI) InstallPackage(token string, reuse bool) bool {
	picker := &api.packages
	picker.mu.Lock()
	selection := picker.pending
	if token == "" || token != selection.token || selection.instance != "" {
		picker.mu.Unlock()
		return false
	}
	picker.pending = packageSelection{}
	picker.mu.Unlock()
	defer selection.cleanup()
	command, err := api.admitFor(selection.id, time.Minute)
	if err != nil {
		return false
	}
	defer command.release()
	owner, ok := command.backend.(interface {
		InstallPackage(context.Context, string, string, string, bool) error
	})
	if !ok || selection.generation != command.generation {
		return false
	}
	err = owner.InstallPackage(plugins.WithRepository(command.ctx, selection.repository), selection.id, selection.path, selection.digest, reuse)
	api.refreshBackend(command.backend, command.generation, false)
	return err == nil
}

// UpdatePackage requires a separate explicit choice of trial mode. The
// host owns the previous identity, archive path and expected content digest.
func (api *PluginsAPI) UpdatePackage(token, mode string) string {
	picker := &api.packages
	picker.mu.Lock()
	s := picker.pending
	if token == "" || token != s.token || s.instance == "" || (mode != "native" && !(mode == "restricted" && s.restricted)) {
		picker.mu.Unlock()
		return "unchanged"
	}
	picker.pending = packageSelection{}
	picker.mu.Unlock()
	defer s.cleanup()
	cmd, err := api.admitFor(s.id, time.Minute)
	if err != nil {
		return "unchanged"
	}
	defer cmd.release()
	owner, ok := cmd.backend.(interface {
		UpdatePackage(context.Context, string, string, string, string, pluginaccess.Mode) (bool, error)
	})
	if !ok || cmd.generation != s.generation {
		return "unchanged"
	}
	committed, err := owner.UpdatePackage(plugins.WithReviewedPort(plugins.WithRepository(cmd.ctx, s.repository), s.reviewedPort), s.id, s.instance, s.path, s.digest, pluginaccess.Mode(mode))
	api.refreshBackend(cmd.backend, cmd.generation, false)
	if !committed {
		return "unchanged"
	}
	if err != nil {
		return "sync_failed"
	}
	return "updated"
}

func (api *PluginsAPI) UninstallPackage(id, token string) bool {
	if validatePublicPluginID(id) != nil || token == "" || len(token) > 64 {
		return false
	}
	command, err := api.admitFor(id, time.Minute)
	if err != nil {
		return false
	}
	defer command.release()
	owner, ok := command.backend.(interface {
		UninstallPackage(context.Context, string, string) error
	})
	if !ok {
		return false
	}
	err = owner.UninstallPackage(command.ctx, id, token)
	api.refreshBackend(command.backend, command.generation, false)
	return err == nil
}
