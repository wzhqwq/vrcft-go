package plugininstall

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

type testSink struct{}

func (testSink) Submit(string, uint64, trackingmodel.TrackingFrame) {}

func TestLiveInstall(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "sample.exe"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"schemaVersion":1,"id":"sample","name":"Sample","version":"1.0.0","description":"local test","protocolMin":1,"protocolMax":1,"entrypoint":"sample.exe","capabilities":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	zip := filepath.Join(t.TempDir(), "sample.zip")
	preview, err := pluginpackage.Pack(dir, zip, pluginpackage.Metadata{Mode: "native"})
	if err != nil {
		t.Fatal(err)
	}
	gate := pluginaccess.New(t.TempDir())
	store, err := New(t.TempDir(), nil, gate)
	if err != nil {
		t.Fatal(err)
	}
	base, err := plugins.NewDirectoryCatalog(plugins.DirectoryCatalogConfig{BuiltinRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	prefs, err := plugins.NewJSONStore(filepath.Join(t.TempDir(), "plugins.json"), 65536)
	if err != nil {
		t.Fatal(err)
	}
	options := plugins.DefaultOptions()
	options.NativeGate = gate
	start := func() plugins.PackageManager {
		m, err := plugins.NewManager(store.Catalog(base), prefs, plugins.NewProcessLauncher(), testSink{}, options)
		if err != nil {
			t.Fatal(err)
		}
		if err = m.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { m.Close(context.Background()) })
		return m.(plugins.PackageManager)
	}
	m := start()
	install := func() error { return m.InstallPackage(t.Context(), "sample", zip, preview.Digest, false) }
	if err = install(); err != nil {
		t.Fatal(err)
	}
	s, ok := m.Get("sample")
	if !ok || s.Enabled || s.NativeAuthorized || s.NativeUnavailable || s.PluginSource != "local" {
		t.Fatal(s)
	}
	if err = m.SetRestrictedAccess(t.Context(), "sample", s.NativeToken); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
		t.Fatal("native-only package accepted restricted grant", err)
	}
	if err = m.Enable(t.Context(), "sample"); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
		t.Fatal(err)
	}
	if err = install(); err == nil {
		t.Fatal("duplicate install")
	}
	if err = m.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	m = start()
	current, ok := m.Get("sample")
	if !ok || current.NativeUnavailable {
		t.Fatal(current)
	}
	if err = os.WriteFile(filepath.Join(store.path("sample"), "payload", "extra.dll"), data[:12], 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.SetNativeAccess(t.Context(), "sample", current.NativeToken, true); err == nil {
		t.Fatal("tampered plugin authorized")
	}
	current, _ = m.Get("sample")
	if !current.NativeUnavailable {
		t.Fatal(current)
	}
	if err = m.UninstallPackage(t.Context(), "sample", current.NativeToken); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 0 {
		t.Fatal(m.List())
	}
	if err = install(); err != nil {
		t.Fatal(err)
	}
	if err = m.UninstallPackage(t.Context(), "sample", current.NativeToken); err == nil {
		t.Fatal("stale uninstall")
	}
}
