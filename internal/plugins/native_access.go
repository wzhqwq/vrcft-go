package plugins

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
)

// Native directory plugins predate package metadata. Bind consent to every
// regular file, including dependencies, and to this catalog installation.
type nativePermission struct {
	restricted     bool
	port           uint16
	verifyErr      error
	crashPaused    bool
	pauseFailed    bool
	cleanupPending bool
	mu             sync.Mutex
	gate           *pluginaccess.Gate
	plugin         InstalledPlugin
	request        pluginaccess.Request
	token          string
	authorized     bool
}

func newNativePermission(gate *pluginaccess.Gate, p InstalledPlugin, installed time.Time) *nativePermission {
	return permissionForConfig(gate, p, installed, nil)
}

func permissionForConfig(gate *pluginaccess.Gate, p InstalledPlugin, installed time.Time, data []byte) *nativePermission {
	identity := fmt.Sprintf("%s\x00%s\x00%d", p.Source, p.RootDir, installed.UnixNano())
	r := &nativePermission{gate: gate, plugin: p, request: pluginaccess.Request{
		PluginID: p.Manifest.ID, Installation: fmt.Sprintf("%x", sha256.Sum256([]byte(identity))), Mode: pluginaccess.Native,
	}}
	if p.Managed != nil && p.Managed.Gate != nil {
		gate = p.Managed.Gate
		r.gate = gate
	}
	r.port, r.restricted = p.restrictedPort(data)
	r.cleanupPending = p.Managed != nil && p.Managed.CleanupPending
	r.refresh()
	if r.restricted {
		candidate := r.request
		candidate.Mode = pluginaccess.Restricted
		candidate.LoopbackUDP = r.port
		if err := gate.Check(candidate); err == nil || errors.Is(err, pluginaccess.ErrPaused) {
			r.request = candidate
		}
	}
	err := gate.Check(r.request)
	r.crashPaused = errors.Is(err, pluginaccess.ErrPaused)
	r.authorized = err == nil
	return r
}

func directoryDigest(p InstalledPlugin) ([32]byte, error) {
	return scanDirectory(p, nil)
}

func scanDirectory(p InstalledPlugin, dest *os.Root) ([32]byte, error) {
	var empty [32]byte
	info, err := os.Lstat(p.RootDir)
	if err != nil || !info.IsDir() {
		return empty, pluginaccess.ErrNotAuthorized
	}
	root, err := os.OpenRoot(p.RootDir)
	if err != nil {
		return empty, err
	}
	defer root.Close()
	files := map[string][32]byte{}
	var total int64
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || len(files) >= 256 || info.Size() > 128<<20 {
			return pluginaccess.ErrNotAuthorized
		}
		total += info.Size()
		if total > 256<<20 {
			return pluginaccess.ErrNotAuthorized
		}
		f, err := root.FS().Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		var sink io.Writer = h
		var out *os.File
		if dest != nil {
			path, err := filepath.Localize(name)
			if err != nil {
				return err
			}
			if err = dest.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			out, err = dest.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			defer out.Close()
			sink = io.MultiWriter(h, out)
		}
		reader := io.TeeReader(io.LimitReader(f, info.Size()+1), sink)
		if name == "manifest.json" {
			if info.Size() > 64<<10 {
				return pluginaccess.ErrNotAuthorized
			}
			data, err := io.ReadAll(reader)
			var manifest Manifest
			if err != nil || int64(len(data)) != info.Size() || json.Unmarshal(data, &manifest) != nil || !reflect.DeepEqual(manifest, p.Manifest) {
				return pluginaccess.ErrNotAuthorized
			}
		} else if n, err := io.Copy(io.Discard, reader); err != nil || n != info.Size() {
			return pluginaccess.ErrNotAuthorized
		}
		if out != nil {
			if err := out.Sync(); err != nil {
				return err
			}
		}
		files[name] = [32]byte(h.Sum(nil))
		return nil
	})
	if err != nil {
		return empty, err
	}
	if _, ok := files["manifest.json"]; !ok {
		return empty, pluginaccess.ErrNotAuthorized
	}
	if _, err := resolveEntrypoint(p.RootDir, p.Manifest.Entrypoint); err != nil {
		return empty, err
	}
	data, err := json.Marshal(files)
	return sha256.Sum256(data), err
}

func (r *nativePermission) updatePort(port uint16, restricted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.port != port || r.restricted != restricted {
		r.port, r.restricted = port, restricted
		r.token = rand.Text()
		if !r.authorized {
			r.request.Mode = pluginaccess.Native
			r.request.LoopbackUDP = 0
		}
	}
}

func (r *nativePermission) refresh() bool {
	if managed := r.plugin.Managed; managed != nil {
		req, err := managed.Verify()
		r.verifyErr = err
		if err == nil && r.request.Mode == pluginaccess.Restricted && managed.Restricted {
			req.Mode = pluginaccess.Restricted
			req.LoopbackUDP = r.port
		}
		if err != nil || req != r.request || r.token == "" {
			r.request = req
			r.authorized = false
			r.token = rand.Text()
		}
		return err == nil
	}
	digest, err := directoryDigest(r.plugin)
	if digest != r.request.Digest || err != nil || r.token == "" {
		r.request.Digest = digest
		r.authorized = false
		r.token = rand.Text()
	}
	return err == nil
}

func (r *nativePermission) overlay(s RuntimeSnapshot) RuntimeSnapshot {
	if r == nil {
		return s
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s.CrashPaused = r.crashPaused
	s.PauseFailed = r.pauseFailed
	s.NativeToken = r.token
	if managed := r.plugin.Managed; managed != nil {
		s.PackagePublisher = managed.Publisher
		s.Repository = managed.Repository
		s.PackageDigest = managed.Digest
	}
	s.ConfigurablePort = r.plugin.Manifest.Permissions != nil && r.plugin.Manifest.Permissions.PortSetting != ""
	s.SupportsRestricted = r.restricted
	s.LoopbackUDP = r.port
	s.NativeAuthorized = r.authorized && r.request.Mode == pluginaccess.Native
	s.RestrictedAuthorized = r.authorized && r.request.Mode == pluginaccess.Restricted
	s.PluginSource = string(r.plugin.Source)
	s.CleanupPending = r.cleanupPending
	s.NativeUnavailable = r.cleanupPending || r.request.Digest == [32]byte{}
	return s
}

func (r *nativePermission) start(ctx context.Context) (*pluginaccess.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.refresh() || !r.authorized {
		return nil, pluginaccess.ErrNotAuthorized
	}
	session, err := r.gate.Start(ctx, r.request)
	if err != nil && ctx.Err() == nil {
		r.authorized = false
		r.token = rand.Text()
	}
	return session, err
}

func (r *nativePermission) change(token string, allow bool, mode pluginaccess.Mode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cleanupPending || token == "" || token != r.token {
		return pluginaccess.ErrNotAuthorized
	}
	if allow {
		if r.authorized || !r.refresh() || token != r.token {
			return pluginaccess.ErrNotAuthorized
		}
		req := r.request
		req.Mode = mode
		req.LoopbackUDP = 0
		if mode == pluginaccess.Restricted {
			if !r.restricted {
				return pluginaccess.ErrNotAuthorized
			}
			req.LoopbackUDP = r.port
		}
		if err := r.gate.Confirm(req); err != nil {
			return err
		}
		r.request = req
		r.authorized = true
	} else {
		r.authorized = false
		if err := r.gate.Revoke(r.request.PluginID); err != nil {
			return err
		}
	}
	r.crashPaused = false
	r.pauseFailed = false
	r.token = rand.Text()
	return nil
}

func (r *nativePermission) pauseAfterCrashes() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.authorized {
		return
	}
	r.authorized = false
	r.crashPaused = true
	r.pauseFailed = r.gate.Pause(r.request) != nil
	r.token = rand.Text()
}

func (m *pluginManager) SetNativeAccess(ctx context.Context, id, token string, allow bool) error {
	return m.setAccess(ctx, id, token, allow, pluginaccess.Native)
}
func (m *pluginManager) SetRestrictedAccess(ctx context.Context, id, token string) error {
	return m.setAccess(ctx, id, token, true, pluginaccess.Restricted)
}
func (m *pluginManager) setAccess(ctx context.Context, id, token string, allow bool, mode pluginaccess.Mode) error {
	if allow && m.options.SafeMode {
		return ErrInvalidState
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := m.controlTarget(id)
	if err != nil {
		return err
	}
	if err = acquireManagerToken(ctx, target.admission); err != nil {
		return err
	}
	m.mu.RLock()
	r := m.permissions[id]
	if target.supervisor != m.supervisors[id] {
		r = nil
	}
	m.mu.RUnlock()
	if r == nil {
		target.admission <- struct{}{}
		return ErrInvalidState
	}
	err = r.change(token, allow, mode)
	target.admission <- struct{}{}
	if err != nil {
		if !allow && !errors.Is(err, pluginaccess.ErrNotAuthorized) {
			return errors.Join(err, m.Disable(ctx, id))
		}
		return err
	}
	if allow {
		return m.Enable(ctx, id)
	}
	return m.Disable(ctx, id)
}
