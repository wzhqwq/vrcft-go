// Package plugininstall manages offline package installation. It never executes
// a payload. The desktop manager owns process shutdown and activation.
package plugininstall

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

var (
	ErrConflict = errors.New("plugin ID already in use")
	ErrChanged  = errors.New("plugin installation changed")
)

// Store lives outside the builtin and development scan roots. Only the host
// may edit this directory. Each installed directory contains a host receipt
// alongside (never inside) the extracted payload.
type Store struct {
	root         string
	reserved     map[string]bool
	gate         *pluginaccess.Gate
	mu           sync.Mutex
	versionGates sync.Map
}

type Receipt struct {
	Repository   string `json:",omitempty"`
	Versioned    bool   `json:",omitempty"`
	ID           string
	Installation string
	Digest       string
}

func New(root string, reservedIDs []string, gate *pluginaccess.Gate) (*Store, error) {
	if !filepath.IsAbs(root) || gate == nil {
		return nil, errors.New("plugin install requires an absolute root and authorization gate")
	}
	s := &Store{root: root, reserved: map[string]bool{}, gate: gate}
	for _, id := range reservedIDs {
		s.reserved[id] = true
	}
	return s, nil
}

func (s *Store) path(id string) string {
	return filepath.Join(s.root, fmt.Sprintf("installed-%x", sha256.Sum256([]byte(id))))
}

// Install requires the digest returned by Inspect before user confirmation.
// A second import cannot replace an installed plugin, even if the IDs match.
func (s *Store) Install(archive, expectedDigest string) (Receipt, error) {
	return s.install(archive, expectedDigest, "")
}
func (s *Store) install(archive, expectedDigest, repository string) (Receipt, error) {
	if len(expectedDigest) != 64 {
		return Receipt{}, ErrChanged
	}
	if err := os.MkdirAll(s.root, 0700); err != nil {
		return Receipt{}, err
	}
	staging, err := os.MkdirTemp(s.root, ".pending-")
	if err != nil {
		return Receipt{}, err
	}
	defer os.RemoveAll(staging)
	checked, err := pluginpackage.Extract(archive, filepath.Join(staging, "payload"), expectedDigest)
	if err != nil {
		return Receipt{}, err
	}
	id := checked.Manifest.ID
	if len(id) > 256 || s.reserved[id] {
		return Receipt{}, ErrConflict
	}
	receipt := Receipt{ID: id, Installation: rand.Text(), Digest: checked.Digest, Repository: repository}
	if receipt.Digest != expectedDigest {
		return Receipt{}, ErrChanged
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return Receipt{}, err
	}
	if err := os.WriteFile(filepath.Join(staging, "receipt.json"), data, 0600); err != nil {
		return Receipt{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.path(id)
	if _, err := os.Lstat(target); err == nil {
		return Receipt{}, ErrConflict
	} else if !errors.Is(err, os.ErrNotExist) {
		return Receipt{}, err
	}
	if err := os.Rename(staging, target); err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}

func (s *Store) Current(id string) (Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current(id)
}

func (s *Store) current(id string) (Receipt, error) {
	r, err := s.readReceipt(s.path(id))
	if err == nil && r.ID != id {
		return Receipt{}, ErrChanged
	}
	return r, err
}

func (s *Store) readReceipt(dir string) (Receipt, error) {
	// A pending removal takes precedence even when the original receipt
	// is locked and could not be deleted.
	if _, err := os.Lstat(filepath.Join(dir, removalRecord)); !errors.Is(err, os.ErrNotExist) {
		return Receipt{}, ErrChanged
	}
	return s.readRecord(dir, "receipt.json")
}

const removalRecord = "removing.json"

func (s *Store) readRecord(dir, name string) (Receipt, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return Receipt{}, err
	}
	if !info.IsDir() {
		return Receipt{}, ErrChanged
	}
	path := filepath.Join(dir, name)
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Receipt{}, ErrChanged
	}
	file, err := os.Open(path)
	if err != nil {
		return Receipt{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil {
		return Receipt{}, err
	}
	var receipt Receipt
	if len(data) > 4096 || json.Unmarshal(data, &receipt) != nil || receipt.ID == "" || s.path(receipt.ID) != dir || receipt.Installation == "" || len(receipt.Digest) != 64 {
		return Receipt{}, ErrChanged
	}
	if receipt.Versioned && name != removalRecord {
		info, err := os.Lstat(s.versionDir(receipt))
		if err != nil || !info.IsDir() {
			return Receipt{}, ErrChanged
		}
	}
	return receipt, nil
}

// Uninstall must be called after stopping the supervisor. Match the instance
// shown in the confirmation dialog, so stale dialogs cannot remove a reinstall.
// User settings and data are stored separately.
func (s *Store) Uninstall(expected Receipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.path(expected.ID)
	if pending, err := s.readRecord(dir, removalRecord); err == nil {
		if pending != expected {
			return ErrChanged
		}
		return s.finishRemoval(dir, pending)
	}
	current, err := s.current(expected.ID)
	if err != nil {
		return err
	}
	if current != expected {
		return ErrChanged
	}
	if err := s.gateFor(expected).Revoke(expected.ID); err != nil {
		return err
	}
	// Store the removal decision separately so even a locked receipt
	// cannot resurrect the installation after a restart.
	if err := writeRecord(dir, removalRecord, expected); err != nil {
		return err
	}
	s.versionGates.Delete(expected)
	return s.finishRemoval(dir, expected)
}

func (s *Store) finishRemoval(dir string, r Receipt) error {
	receipt := filepath.Join(dir, "receipt.json")
	if _, err := os.Lstat(receipt); !errors.Is(err, os.ErrNotExist) {
		active, err := s.readRecord(dir, "receipt.json")
		if err != nil || active != r {
			return ErrChanged
		}
		if err := os.Remove(receipt); err != nil {
			return errors.Join(plugins.ErrCleanupPending, err)
		}
	}
	// Windows may briefly retain an executable mapping after process exit.
	// Retry only while the durable removal marker still identifies this instance.
	err := removePayloads(dir, r)
	for _, delay := range []time.Duration{10 * time.Millisecond, 30 * time.Millisecond, 90 * time.Millisecond} {
		if !errors.Is(err, os.ErrPermission) {
			break
		}
		time.Sleep(delay)
		if pending, readErr := s.readRecord(dir, removalRecord); readErr != nil || pending != r {
			break
		}
		err = removePayloads(dir, r)
	}
	if err != nil {
		return errors.Join(plugins.ErrCleanupPending, err)
	}
	return nil
}

func removePayloads(dir string, r Receipt) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() != removalRecord {
			if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(filepath.Join(dir, removalRecord)); err != nil {
		return err
	}
	if err := os.Remove(dir); err != nil {
		return errors.Join(err, writeRecord(dir, removalRecord, r))
	}
	return nil
}

// permissions binds a verified package to this instance. Only the user may
// select native mode, even when the package declares it as required.
func (r Receipt) permissions(verified pluginpackage.Preview, mode pluginaccess.Mode) (pluginaccess.Request, error) {
	digest, err := hex.DecodeString(r.Digest)
	if err != nil || len(digest) != sha256.Size || verified.Digest != r.Digest || verified.Manifest.ID != r.ID {
		return pluginaccess.Request{}, ErrChanged
	}
	req := pluginaccess.Request{PluginID: r.ID, Installation: r.Installation, Mode: mode, Digest: [sha256.Size]byte(digest)}
	switch mode {
	case pluginaccess.Restricted:
		if verified.Metadata.Mode != "restricted" {
			return pluginaccess.Request{}, pluginaccess.ErrNotAuthorized
		}
		req.LoopbackUDP = verified.Metadata.UDPPort
	case pluginaccess.Native:
	default:
		return pluginaccess.Request{}, pluginaccess.ErrNotAuthorized
	}
	return req, nil
}
