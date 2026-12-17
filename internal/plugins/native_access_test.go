package plugins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
)

func TestNativePermissionMigration(t *testing.T) {
	for _, dev := range []bool{false, true} {
		root := t.TempDir()
		manifest := validManifest()
		id := manifest.ID
		dir := writeCatalogPlugin(t, root, "driver", manifest)
		catalog := newCatalog(t, root)
		if dev {
			catalog = newCatalog(t, t.TempDir(), root)
		}
		settings := emptyPluginSettings()
		settings.Plugins[id] = PluginPreference{Enabled: true}
		store := newManagerTestStore(settings)
		options := DefaultOptions()
		options.NativeGate = pluginaccess.New(t.TempDir())
		factory := newManagerTestSupervisorFactory()
		api, err := newManager(catalog, store, managerTestLauncher{}, managerTestFrameSink{}, options, managerDependencies{newSupervisor: factory.create})
		if err != nil {
			t.Fatal(err)
		}
		m := api.(*pluginManager)
		if err = m.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer m.Close(context.Background())
		s := m.List()[0]
		if !s.Enabled || s.NativeAuthorized || s.NativeToken == "" || m.supervisors[id].Snapshot().Enabled {
			t.Fatal("migration", s)
		}
		if err = m.Enable(t.Context(), id); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
			t.Fatal(err)
		}
		if err = m.SetNativeAccess(t.Context(), id, s.NativeToken, true); err != nil {
			t.Fatal(err)
		}
		approved := m.List()[0]
		if !approved.NativeAuthorized || !approved.Enabled {
			t.Fatal(approved)
		}
		if err = m.SetNativeAccess(t.Context(), id, s.NativeToken, true); err == nil {
			t.Fatal("replayed confirmation")
		}
		record := m.permissions[id]
		reloaded := newNativePermission(options.NativeGate, record.plugin, approved.InstalledAt)
		if !reloaded.authorized {
			t.Fatal("lost permission after rescan")
		}
		if newNativePermission(options.NativeGate, record.plugin, approved.InstalledAt.Add(1)).authorized {
			t.Fatal("grant transferred to another installation")
		}
		session, err := record.start(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		session.Close()
		if err = os.WriteFile(filepath.Join(dir, "extra.dll"), []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = record.start(t.Context()); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
			t.Fatal("modified on restart", err)
		}
		if err = m.SetNativeAccess(t.Context(), id, approved.NativeToken, true); err == nil {
			t.Fatal("accepted stale payload")
		}
		changed := m.List()[0]
		if changed.NativeAuthorized || changed.NativeToken == approved.NativeToken {
			t.Fatal(changed)
		}
		if err = m.SetNativeAccess(t.Context(), id, changed.NativeToken, true); err != nil {
			t.Fatal(err)
		}
		if err = m.SetNativeAccess(t.Context(), id, m.List()[0].NativeToken, false); err != nil {
			t.Fatal(err)
		}
		if s = m.List()[0]; s.Enabled || s.NativeAuthorized {
			t.Fatal(s)
		}
		if _, err = record.start(t.Context()); err == nil {
			t.Fatal("restart after revoke")
		}
	}
}
