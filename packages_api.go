package main

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
)

type PackagePreview struct {
	SupportsRestricted bool     `json:"supportsRestricted,omitempty"`
	LoopbackUDP        uint16   `json:"loopbackUDP,omitempty"`
	Token              string   `json:"token,omitempty"`
	ID                 string   `json:"id,omitempty"`
	Name               string   `json:"name,omitempty"`
	Version            string   `json:"version,omitempty"`
	Publisher          string   `json:"publisher,omitempty"`
	Digest             string   `json:"digest,omitempty"`
	Capabilities       []string `json:"capabilities,omitempty"`
	Issue              string   `json:"issue,omitempty"`
}

type packageSelection struct {
	id, path, digest, token string
	generation              uint64
}

type packagePicker struct {
	mu      sync.Mutex
	pending packageSelection
	choose  func(context.Context) (string, error)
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
	m := result.Manifest
	if validatePublicPluginID(m.ID) != nil || !validPublicText(m.Version, maxPublicPluginVersionBytes) {
		return PackagePreview{Issue: "invalid"}
	}
	if _, exists := findPluginSnapshot(backend.Plugins(), m.ID); exists || m.ID == "steamlink" || m.ID == "pico-connect" {
		return PackagePreview{Issue: "conflict"}
	}

	picker.pending = packageSelection{id: m.ID, path: path, digest: result.Digest, token: rand.Text(), generation: generation}
	return PackagePreview{SupportsRestricted: result.Metadata.Mode == "restricted", LoopbackUDP: result.Metadata.UDPPort, Token: picker.pending.token, ID: m.ID, Name: m.Name, Version: m.Version, Publisher: result.Metadata.Publisher, Digest: result.Digest, Capabilities: capabilityNames(m.Capabilities)}
}

// InstallPackage consumes a single preview. No executable path or metadata
// supplied by the web view participates in the install.
func (api *PluginsAPI) InstallPackage(token string, reuse bool) bool {
	picker := &api.packages
	picker.mu.Lock()
	selection := picker.pending
	if token == "" || token != selection.token {
		picker.mu.Unlock()
		return false
	}
	picker.pending = packageSelection{}
	picker.mu.Unlock()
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
	err = owner.InstallPackage(command.ctx, selection.id, selection.path, selection.digest, reuse)
	api.refreshBackend(command.backend, command.generation, false)
	return err == nil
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
