package plugininstall

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
)

// Request reconstructs the permission prompt from the installed payload.
// Never accept package claims or an executable path back from the UI.
func (s *Store) Request(expected Receipt, mode pluginaccess.Mode) (pluginaccess.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verify(expected, mode)
}

// Confirm rechecks the installation shown in the prompt under the same lock
// as uninstall, so an old prompt cannot replace a newer grant.
func (s *Store) Confirm(expected Receipt, mode pluginaccess.Mode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, err := s.verify(expected, mode)
	if err != nil {
		return err
	}
	return s.gateFor(expected).Confirm(req)
}

// Start checks the installed bytes again, including newly added libraries,
// before opening an authorization session. This does not start a process.
func (s *Store) Start(ctx context.Context, expected Receipt, mode pluginaccess.Mode) (*pluginaccess.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, err := s.verify(expected, mode)
	if err != nil {
		return nil, err
	}
	return s.gateFor(expected).Start(ctx, req)
}

func (s *Store) verify(expected Receipt, mode pluginaccess.Mode) (pluginaccess.Request, error) {
	var empty pluginaccess.Request
	r, err := s.current(expected.ID)
	if err != nil {
		return empty, err
	}
	if r != expected {
		return empty, ErrChanged
	}
	return s.verifyPayload(r, mode)
}

func (s *Store) verifyPayload(r Receipt, mode pluginaccess.Mode) (pluginaccess.Request, error) {
	var empty pluginaccess.Request
	path := filepath.Join(s.versionDir(r), "payload")
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return empty, ErrChanged
	}
	preview, err := pluginpackage.VerifyDirectory(path, r.Digest)
	if err != nil {
		return empty, errors.Join(ErrChanged, err)
	}
	return r.permissions(preview, mode)
}
