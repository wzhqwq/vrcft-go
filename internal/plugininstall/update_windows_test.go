package plugininstall

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

type updateDriver struct{ version string }

func (d updateDriver) Descriptor() pluginapi.Descriptor {
	return pluginapi.Descriptor{ID: "sample", Name: "Sample", Version: d.version, Description: "local test", APIVersion: pluginapi.APIVersion, Capabilities: trackingmodel.CapabilityEye}
}
func (d updateDriver) Run(ctx context.Context, h pluginapi.Host) error {
	h.PublishStatus(pluginapi.DeviceStatus{State: pluginapi.DeviceDisconnected})
	for event := range h.Events() {
		if _, ok := event.(pluginapi.ShutdownRequested); ok {
			return nil
		}
	}
	return nil
}

func TestLiveUpdateRollback(t *testing.T) {
	t.Setenv("VRCFT_TEST_UPDATE", "1")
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
	pack := func(version, actual string) (string, string) {
		manifest := fmt.Sprintf(`{"schemaVersion":1,"id":"sample","name":"Sample","version":"%s","description":"local test","protocolMin":1,"protocolMax":1,"entrypoint":"sample.exe","capabilities":1}`, version)
		if err = os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "version"), []byte(actual), 0600); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "driver.zip")
		preview, err := pluginpackage.Pack(dir, path, pluginpackage.Metadata{Mode: "native", Publisher: version})
		if err != nil {
			t.Fatal(err)
		}
		return path, preview.Digest
	}
	first, d1 := pack("1.0.0", "1.0.0")
	bad, db := pack("2.0.0", "1.0.0")
	second, d2 := pack("2.0.0", "2.0.0")
	opts := plugins.DefaultOptions()
	opts.NativeGate = pluginaccess.New(t.TempDir())
	store, err := New(t.TempDir(), nil, opts.NativeGate)
	if err != nil {
		t.Fatal(err)
	}
	base, err := plugins.NewDirectoryCatalog(plugins.DirectoryCatalogConfig{BuiltinRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	prefs, err := plugins.NewJSONStore(filepath.Join(t.TempDir(), "settings.json"), 65536)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	var m plugins.PackageManager
	start := func() {
		owner, err := plugins.NewManager(store.Catalog(base), prefs, plugins.NewProcessLauncher(), testSink{}, opts)
		if err != nil {
			t.Fatal(err)
		}
		m = owner.(plugins.PackageManager)
		if err = m.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { owner.Close(context.Background()) })
	}
	start()
	const origin = "https://example.org/index.json"
	if err = m.InstallPackage(plugins.WithRepository(ctx, origin), "sample", first, d1, false); err != nil {
		t.Fatal(err)
	}
	if err = m.UpdateConfig(ctx, "sample", pluginapi.Config{Revision: 1, Data: json.RawMessage(`{"gain":2}`)}); err != nil {
		t.Fatal(err)
	}
	if err = m.SetNativeAccess(ctx, "sample", m.List()[0].NativeToken, true); err != nil {
		t.Fatal(err)
	}
	check := func(version string) plugins.RuntimeSnapshot {
		for {
			s := m.List()[0]
			if s.Version != version || !s.Enabled || !s.NativeAuthorized || ctx.Err() != nil {
				t.Fatalf("expected %s: %+v", version, s)
			}
			if s.State == plugins.StateRunning && s.DeviceStatus.State == pluginapi.DeviceDisconnected {
				config, _ := m.PluginConfig("sample")
				if config.Revision != 1 || string(config.Data) != `{"gain":2}` {
					t.Fatal(config)
				}
				return s
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	old := check("1.0.0")
	if err = m.UpdatePackage(ctx, "sample", old.NativeToken, bad, d2, pluginaccess.Native); err == nil || check("1.0.0").SessionID != old.SessionID {
		t.Fatal("archive mismatch must be rejected before pausing the old session")
	}
	original, err := store.Current("sample")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate startup while an interrupted trial has files but no active receipt.
	pending, err := store.prepareUpdate(original, second, d2, "")
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := New(store.root, nil, opts.NativeGate)
	if err != nil {
		t.Fatal(err)
	}
	items, err := reopened.Catalog(base).Scan(ctx)
	pending.Discard()
	if err != nil || len(items) != 1 || items[0].Manifest.Version != "1.0.0" {
		t.Fatalf("uncommitted package discovered: %+v %v", items, err)
	}
	if err = m.UpdatePackage(ctx, "sample", old.NativeToken, bad, db, pluginaccess.Native); err == nil {
		t.Fatal("bad handshake committed")
	}
	restored := check("1.0.0")
	if restored.Repository != origin || restored.SessionID == old.SessionID {
		t.Fatal("old plugin was not restarted")
	}
	const replacement = "https://example.org/next/index.json"
	if err = m.UpdatePackage(plugins.WithRepository(ctx, replacement), "sample", restored.NativeToken, second, d2, pluginaccess.Native); err != nil {
		t.Fatal(err)
	}
	check("2.0.0")
	if err = m.UpdatePackage(ctx, "sample", old.NativeToken, first, d1, pluginaccess.Native); err == nil {
		t.Fatal("accepted stale update")
	}
	if err = m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	opts.SafeMode = true
	start()
	paused := m.List()[0]
	if !paused.Enabled || !paused.NativeAuthorized || paused.SessionID != 0 || paused.PID != 0 {
		t.Fatal("unsafe startup", paused)
	}
	if m.Enable(ctx, "sample") == nil || m.Restart(ctx, "sample") == nil || m.UpdatePackage(ctx, "sample", paused.NativeToken, first, d1, pluginaccess.Native) == nil {
		t.Fatal("safe mode permitted execution")
	}
	if err = m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	opts.SafeMode = false
	start()
	if check("2.0.0").Repository != replacement {
		t.Fatal("lost repository after restart")
	}
	if err = m.Disable(ctx, "sample"); err != nil {
		t.Fatal(err)
	}
	if err = m.UpdatePackage(ctx, "sample", m.List()[0].NativeToken, first, d1, pluginaccess.Native); err != nil {
		t.Fatal(err)
	}
	if err = m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	start()
	s := m.List()[0]
	if s.Repository != "" || s.Version != "1.0.0" || s.Enabled || !s.NativeAuthorized || s.SessionID != 0 {
		t.Fatalf("replacement lost disabled state: %+v", s)
	}
	if err = m.UninstallPackage(ctx, "sample", s.NativeToken); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(store.path("sample")); !os.IsNotExist(err) {
		t.Fatal("uninstall left version directories", err)
	}
}
