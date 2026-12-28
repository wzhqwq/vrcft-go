package plugins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
)

func TestDirectoryPermissions(t *testing.T) {
	for _, dev := range []bool{false, true} {
		root := t.TempDir()
		manifest := validManifest()
		manifest.Permissions = &Permissions{LoopbackUDP: 9015, PortSetting: "listenPort"}
		min, max := int32(1), int32(65535)
		manifest.ConfigForm = &ConfigForm{Fields: []ConfigField{{Key: "listenPort", Type: "integer", Default: "9015", En: "Port", Zh: "端口", Min: &min, Max: &max}}}
		id := manifest.ID
		dir := writeCatalogPlugin(t, root, "driver", manifest)
		catalog := newCatalog(t, root)
		if dev {
			catalog = newCatalog(t, t.TempDir(), root)
		}
		opts := DefaultOptions()
		opts.NativeGate = pluginaccess.New(t.TempDir())
		factory := newManagerTestSupervisorFactory()
		api, err := newManager(catalog, newManagerTestStore(emptyPluginSettings()), managerTestLauncher{}, managerTestFrameSink{}, opts, managerDependencies{newSupervisor: factory.create})
		if err != nil {
			t.Fatal(err)
		}
		m := api.(*pluginManager)
		if err = m.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		defer m.Close(context.Background())
		before := m.List()[0]
		if !before.SupportsRestricted || before.LoopbackUDP != 9015 || before.RestrictedAuthorized {
			t.Fatal(before)
		}
		cfg := pluginapi.Config{Revision: 1, Data: []byte(`{"listenPort":9016}`)}
		if err = m.UpdateConfig(t.Context(), id, cfg); err != nil {
			t.Fatal(err)
		}
		if err = m.SetRestrictedAccess(t.Context(), id, before.NativeToken); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
			t.Fatal("stale consent", err)
		}
		current := m.List()[0]
		if current.LoopbackUDP != 9016 {
			t.Fatal(current)
		}
		if err = m.SetRestrictedAccess(t.Context(), id, current.NativeToken); err != nil {
			t.Fatal(err)
		}
		r := m.permissions[id]
		if !m.List()[0].RestrictedAuthorized || r.request.LoopbackUDP != 9016 {
			t.Fatal(m.List())
		}
		if err = m.UpdateConfig(t.Context(), id, pluginapi.Config{Revision: 2, Data: []byte(`{"listenPort":9017}`)}); err == nil {
			t.Fatal("port changed without consent")
		}
		if !permissionForConfig(opts.NativeGate, r.plugin, current.InstalledAt, cfg.Data).authorized || permissionForConfig(opts.NativeGate, r.plugin, current.InstalledAt, nil).authorized {
			t.Fatal("grant not bound to configured port")
		}
		stage := r.plugin.stageFor(r.request)
		if err = stage(filepath.Join(t.TempDir(), "copy")); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "extra.dll"), []byte("extra"), 0600); err != nil {
			t.Fatal(err)
		}
		if err = stage(filepath.Join(t.TempDir(), "changed")); err == nil {
			t.Fatal("staged changed content")
		}
	}
}
