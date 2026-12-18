package plugininstall

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

func (s *Store) versionDir(r Receipt) string {
	dir := s.path(r.ID)
	if r.Versioned {
		dir = filepath.Join(dir, fmt.Sprintf("version-%x", sha256.Sum256([]byte(r.Installation))))
	}
	return dir
}

// Each replacement has its own grant. A trial never overwrites the current
// grant and an abandoned version cannot be discovered by catalog scanning.
func (s *Store) gateFor(r Receipt) *pluginaccess.Gate {
	if !r.Versioned {
		return s.gate
	}
	g, _ := s.versionGates.LoadOrStore(r, pluginaccess.New(filepath.Join(s.versionDir(r), "grants")))
	return g.(*pluginaccess.Gate)
}

func (s *Store) prepareUpdate(old Receipt, path, digest, repository string) (*plugins.PendingUpdate, error) {
	if current, err := s.Current(old.ID); err != nil || current != old || old.Digest == digest {
		return nil, ErrChanged
	}
	next := Receipt{Versioned: true, ID: old.ID, Installation: rand.Text(), Digest: digest, Repository: repository}
	dir := s.versionDir(next)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	prepared, committed := false, false
	discard := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !committed {
			s.versionGates.Delete(next)
			_ = os.RemoveAll(dir)
		}
	}
	defer func() {
		if !prepared {
			discard()
		}
	}()
	checked, err := pluginpackage.Extract(path, filepath.Join(dir, "payload"), digest)
	if err != nil || checked.Manifest.ID != old.ID {
		return nil, errors.Join(ErrChanged, err)
	}
	candidate, err := s.plugin(next)
	if err != nil {
		return nil, err
	}
	candidate.Managed.Verify = func() (pluginaccess.Request, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if committed {
			return s.verify(next, pluginaccess.Native)
		}
		if current, err := s.current(old.ID); err != nil || current != old {
			return pluginaccess.Request{}, ErrChanged
		}
		return s.verifyPayload(next, pluginaccess.Native)
	}
	commit := func(pref plugins.PluginPreference) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if current, err := s.current(old.ID); err != nil || current != old || committed {
			return ErrChanged
		}
		if _, err := s.verifyPayload(next, pluginaccess.Native); err != nil {
			return err
		}
		snapshot := struct {
			Receipt    Receipt
			Preference plugins.PluginPreference
		}{old, pref}
		if err := writeRecord(dir, "previous.json", snapshot); err != nil {
			return err
		}
		// Only receipt.json selects a version. All earlier failures leave the old
		// executable, settings and authorization exactly where they were.
		if err := writeRecord(s.path(old.ID), "receipt.json", next); err != nil {
			return err
		}
		committed = true
		s.versionGates.Delete(old)
		return nil
	}
	prepared = true
	return &plugins.PendingUpdate{Plugin: candidate, Commit: commit, Discard: discard}, nil
}

func writeRecord(dir, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".record-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
