// Package pluginaccess owns host-side authorization for verified plugin installations.
// A grant is not a sandbox. The launcher must enforce the selected mode and
// terminate the process tree when the session is cancelled.
package pluginaccess

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"unicode/utf8"
)

type Mode string

const (
	Restricted Mode = "restricted"
	Native     Mode = "native"
)

var ErrNotAuthorized = errors.New("plugin requires explicit authorization")
var ErrPaused = fmt.Errorf("%w: paused after repeated failures", ErrNotAuthorized)

// The normal record preserves the original grant encoding. Older hosts
// reject a paused record because they require exact canonical bytes.
type grantRecord struct {
	Request
	Paused bool `json:",omitempty"`
}

// Request must be reconstructed by the host from verified files at every launch.
// Installation is host-assigned and changes on reinstall. No publisher claims
// or directory source can grant privileges.
type Request struct {
	PluginID     string
	Installation string
	Digest       [sha256.Size]byte
	Mode         Mode
	LoopbackUDP  uint16
}

func (r Request) valid() bool {
	return len(r.PluginID) > 0 && len(r.PluginID) <= 256 && utf8.ValidString(r.PluginID) &&
		len(r.Installation) > 0 && len(r.Installation) <= 256 && utf8.ValidString(r.Installation) &&
		r.Digest != [sha256.Size]byte{} && (r.Mode == Restricted || r.Mode == Native && r.LoopbackUDP == 0)
}

// Gate is shared by all launchers in one host. Its directory is host-private.
type Gate struct {
	mu      sync.Mutex
	dir     string
	active  map[string]*Session
	blocked map[string]bool
}

func New(dir string) *Gate {
	return &Gate{dir: dir, active: make(map[string]*Session), blocked: make(map[string]bool)}
}

func (g *Gate) path(id string) string {
	return filepath.Join(g.dir, fmt.Sprintf("%x.grant", sha256.Sum256([]byte(id))))
}

// Confirm records the exact request approved by the user, never a wildcard.
func (g *Gate) Confirm(r Request) error {
	if !r.valid() || !filepath.IsAbs(g.dir) {
		return ErrNotAuthorized
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.write(grantRecord{Request: r})
}

// Pause replaces only the exact current grant after the retry budget runs out.
func (g *Gate) Pause(r Request) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !r.valid() || !filepath.IsAbs(g.dir) || g.blocked[r.PluginID] {
		return ErrNotAuthorized
	}
	if err := g.check(r); err != nil {
		return err
	}
	g.stop(r.PluginID)
	if err := g.write(grantRecord{Request: r, Paused: true}); err != nil {
		g.blocked[r.PluginID] = true
		return err
	}
	return nil
}

func (g *Gate) write(r grantRecord) error {
	if err := os.MkdirAll(g.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(g.dir, ".grant-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	data, err := json.Marshal(r)
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), g.path(r.PluginID)); err != nil {
		return err
	}
	g.stop(r.PluginID)
	delete(g.blocked, r.PluginID)
	return nil
}

func (g *Gate) stop(id string) {
	if old := g.active[id]; old != nil {
		old.cancel()
		delete(g.active, id)
	}
}

func (g *Gate) Revoke(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stop(id)
	if !filepath.IsAbs(g.dir) {
		return ErrNotAuthorized
	}
	err := os.Remove(g.path(id))
	if err == nil || errors.Is(err, os.ErrNotExist) {
		delete(g.blocked, id)
		return nil
	}
	// Keep restarts blocked even when persistence fails. The caller must
	// report the failed revocation and retry before the host exits.
	g.blocked[id] = true
	return err
}

type Session struct {
	ctx     context.Context
	cancel  context.CancelFunc
	request Request
}

func (s *Session) Request() Request      { return s.request }
func (s *Session) Done() <-chan struct{} { return s.ctx.Done() }
func (s *Session) Err() error            { return s.ctx.Err() }
func (s *Session) Close()                { s.cancel() }

// Start grants one active session per plugin. The parent is the process lifetime.
func (g *Gate) Start(parent context.Context, r Request) (*Session, error) {
	if !r.valid() || !filepath.IsAbs(g.dir) {
		return nil, ErrNotAuthorized
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if parent == nil || g.blocked[r.PluginID] {
		return nil, ErrNotAuthorized
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	if err := g.check(r); err != nil {
		return nil, err
	}
	if old := g.active[r.PluginID]; old != nil && old.Err() == nil {
		return nil, errors.New("plugin session already active")
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Session{ctx: ctx, cancel: cancel, request: r}
	g.active[r.PluginID] = s
	context.AfterFunc(ctx, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.active[r.PluginID] == s {
			delete(g.active, r.PluginID)
		}
	})
	return s, nil
}

// Check reports whether the persisted grant matches, without opening a session.
func (g *Gate) Check(r Request) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !r.valid() || !filepath.IsAbs(g.dir) || g.blocked[r.PluginID] {
		return ErrNotAuthorized
	}
	return g.check(r)
}

func (g *Gate) check(r Request) error {
	f, err := os.Open(g.path(r.PluginID))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotAuthorized
	}
	if err != nil {
		return err
	}
	defer f.Close()
	// Exact canonical bytes reject truncated, duplicated, and unknown fields.
	want, err := json.Marshal(r)
	if err != nil {
		return err
	}
	paused, err := json.Marshal(grantRecord{Request: r, Paused: true})
	if err != nil {
		return err
	}
	got, err := io.ReadAll(io.LimitReader(f, int64(len(paused)+1)))
	if err != nil {
		return err
	}
	if bytes.Equal(paused, got) {
		return ErrPaused
	}
	if !bytes.Equal(want, got) {
		return ErrNotAuthorized
	}
	return nil
}
