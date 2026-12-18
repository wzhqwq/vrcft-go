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
	check := func(want string) {
		t.Helper()
		current, _ = m.Get("sample")
		if got := m.CheckIntegrity(t.Context(), "sample", current.NativeToken); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	check("verified")
	payload := filepath.Join(store.path("sample"), "payload")
	executable := filepath.Join(payload, "sample.exe")
	if err = os.Remove(executable); err != nil {
		t.Fatal(err)
	}
	check("missing")
	if err = os.WriteFile(executable, append(data, 0), 0600); err != nil {
		t.Fatal(err)
	}
	check("checksum")
	if err = os.WriteFile(executable, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(store.path("sample"), "payload", "extra.dll"), data[:12], 0600); err != nil {
		t.Fatal(err)
	}
	check("unexpected")
	current, _ = m.Get("sample")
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
	// The Windows handle does not share deletion. Removal must leave a
	// retryable, non-runnable entry even after restarting the host.
	lock, err := os.Open(filepath.Join(store.path("sample"), "payload", "sample.exe"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	current, _ = m.Get("sample")
	if err = m.UninstallPackage(t.Context(), "sample", current.NativeToken); !errors.Is(err, plugins.ErrCleanupPending) {
		t.Fatal("expected pending cleanup", err)
	}
	current, _ = m.Get("sample")
	if !current.CleanupPending || current.Enabled || current.NativeAuthorized || m.SetNativeAccess(t.Context(), "sample", current.NativeToken, true) == nil {
		t.Fatal(current)
	}
	if err = m.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	m = start()
	current, ok = m.Get("sample")
	if !ok || !current.CleanupPending || !current.NativeUnavailable {
		t.Fatal(current)
	}
	lock.Close()
	if err = m.UninstallPackage(t.Context(), "sample", current.NativeToken); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 0 {
		t.Fatal(m.List())
	}
	if err = install(); err != nil {
		t.Fatal(err)
	}
	// The receipt itself may be open in a backup or indexing tool.
	receipt, err := os.Open(filepath.Join(store.path("sample"), "receipt.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer receipt.Close()
	current, _ = m.Get("sample")
	if err = m.UninstallPackage(t.Context(), "sample", current.NativeToken); !errors.Is(err, plugins.ErrCleanupPending) {
		t.Fatal("receipt lock", err)
	}
	if _, err = store.Current("sample"); err == nil {
		t.Fatal("removing receipt remained active")
	}
	if err = m.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	receipt.Close()
	m = start()
	if len(m.List()) != 0 {
		t.Fatal("startup did not complete cleanup")
	}
	if _, err = os.Stat(store.path("sample")); !os.IsNotExist(err) {
		t.Fatal("residual directory", err)
	}
}
