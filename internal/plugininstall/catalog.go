package plugininstall

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

type catalog struct {
	base  plugins.Catalog
	store *Store
}

func (s *Store) Catalog(base plugins.Catalog) plugins.Catalog { return &catalog{base, s} }

func (c *catalog) Scan(ctx context.Context) ([]plugins.InstalledPlugin, error) {
	items, err := c.base.Scan(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, item := range items {
		seen[item.Manifest.ID] = true
	}
	entries, err := os.ReadDir(c.store.root)
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "installed-") {
			continue
		}
		dir := filepath.Join(c.store.root, entry.Name())
		if pending, err := c.store.readRecord(dir, removalRecord); err == nil {
			if seen[pending.ID] || c.store.reserved[pending.ID] {
				continue
			}
			if err := c.store.Uninstall(pending); err != nil {
				items = append(items, plugins.InstalledPlugin{Source: "local", Manifest: plugins.Manifest{ID: pending.ID, Name: pending.ID}, Managed: &plugins.ManagedPackage{
					CleanupPending: true, Repository: pending.Repository,
					Verify: func() (pluginaccess.Request, error) { return pluginaccess.Request{}, ErrChanged },
					Remove: func() error { return c.store.Uninstall(pending) },
				}})
			}
			continue
		}
		r, err := c.store.readReceipt(dir)
		if err != nil || seen[r.ID] || c.store.reserved[r.ID] {
			continue
		}
		p, err := c.store.plugin(r)
		if err != nil {
			// Keep a damaged payload removable without trusting its manifest.
			p = plugins.InstalledPlugin{Source: "local", Manifest: plugins.Manifest{ID: r.ID, Name: r.ID}, Managed: &plugins.ManagedPackage{
				Repository: r.Repository,
				Verify: func() (pluginaccess.Request, error) {
					// A repaired payload still needs a fresh manifest and supervisor.
					_, err := c.store.Request(r, pluginaccess.Native)
					if err == nil {
						err = plugins.ErrRediscover
					}
					return pluginaccess.Request{}, err
				},
				Remove: func() error { return c.store.Uninstall(r) },
			}}
		}
		items = append(items, p)
	}
	return items, nil
}

func (c *catalog) Install(id, path, digest, repository string) (plugins.InstalledPlugin, error) {
	var empty plugins.InstalledPlugin
	preview, err := pluginpackage.Inspect(path)
	if err != nil || preview.Digest != digest || preview.Manifest.ID != id {
		return empty, ErrChanged
	}
	r, err := c.store.install(path, digest, repository)
	if err != nil {
		return empty, err
	}
	p, err := c.store.plugin(r)
	if err != nil {
		return empty, errors.Join(err, c.store.Uninstall(r))
	}
	return p, nil
}

func (s *Store) plugin(r Receipt) (plugins.InstalledPlugin, error) {
	path := filepath.Join(s.versionDir(r), "payload")
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return plugins.InstalledPlugin{}, ErrChanged
	}
	preview, err := pluginpackage.VerifyDirectory(path, r.Digest)
	if err != nil || preview.Manifest.ID != r.ID {
		return plugins.InstalledPlugin{}, ErrChanged
	}
	return plugins.InstalledPlugin{
		Source: "local", RootDir: path, Manifest: preview.Manifest, Executable: filepath.Join(path, preview.Manifest.Entrypoint),
		Managed: &plugins.ManagedPackage{
			Digest: r.Digest,
			Gate:   s.gateFor(r), Publisher: preview.Metadata.Publisher,
			Repository: r.Repository,
			Prepare: func(path, digest, repository string) (*plugins.PendingUpdate, error) {
				return s.prepareUpdate(r, path, digest, repository)
			},
			Restricted: preview.Metadata.Mode == "restricted", UDPPort: preview.Metadata.UDPPort,
			Stage:  func(dest string) error { return pluginpackage.Stage(path, dest, r.Digest) },
			Verify: func() (pluginaccess.Request, error) { return s.Request(r, pluginaccess.Native) },
			Remove: func() error { return s.Uninstall(r) },
		},
	}, nil
}
