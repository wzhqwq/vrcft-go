package pluginpackage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type repositoryIndex struct {
	Schema   int       `json:"schemaVersion"`
	Packages []Release `json:"packages"`
}

func (index repositoryIndex) valid() bool {
	ids, files := map[string]bool{}, map[string]bool{}
	for _, r := range index.Packages {
		name := strings.ToLower(r.File)
		if !r.valid() || ids[r.ID] || files[name] {
			return false
		}
		files[name] = true
		ids[r.ID] = true
	}
	return true
}

// WriteIndex inspects each ZIP for this platform and records its archive hash.
// Publish the resulting file alongside the original ZIPs.
func WriteIndex(output string, archives []string) error {
	if len(archives) == 0 || len(archives) > 256 || !strings.HasSuffix(output, ".json") || validPath(filepath.Base(output)) != nil {
		return ErrRepository
	}
	index := repositoryIndex{Schema: 1}
	for _, path := range archives {
		p, err := Inspect(path)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		index.Packages = append(index.Packages, Release{ID: p.Manifest.ID, Name: p.Manifest.Name, Version: p.Manifest.Version, File: filepath.Base(path), SHA256: hex.EncodeToString(h.Sum(nil))})
	}
	if !index.valid() {
		return ErrRepository
	}
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil || len(data) > 1<<20 {
		return ErrRepository
	}
	f, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(output)
	}
	return err
}
