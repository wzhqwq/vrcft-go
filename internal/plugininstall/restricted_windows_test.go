package plugininstall

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/pluginruntime"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

type relayDriver struct{ input *pluginruntime.Loopback }

func (relayDriver) Descriptor() pluginapi.Descriptor {
	return pluginapi.Descriptor{APIVersion: pluginapi.APIVersion, ID: "sample", Name: "Sample", Version: "1.0.0", Description: "local test", Capabilities: trackingmodel.CapabilityEye}
}
func (d relayDriver) Run(ctx context.Context, host pluginapi.Host) error {
	packet, err := d.input.Receive(ctx)
	if err != nil || string(packet) != "tracking" {
		return errors.New("missing datagram")
	}
	host.PublishStatus(pluginapi.DeviceStatus{State: pluginapi.DeviceReady})
	for ev := range host.Events() {
		if _, ok := ev.(pluginapi.ShutdownRequested); ok {
			return nil
		}
	}
	return nil
}

func TestMain(m *testing.M) {
	if os.Getenv("VRCFT_TEST_UPDATE") == "1" && os.Getenv(pluginruntime.PipeNameEnv) != "" {
		v, err := os.ReadFile("version")
		if err != nil || pluginruntime.Main(updateDriver{string(v)}) != nil {
			os.Exit(27)
		}
		os.Exit(0)
	}
	if os.Getenv("VRCFT_UDP_PIPE") != "" {
		if os.Getenv("VRCFT_SECRET_CANARY") != "" {
			os.Exit(21)
		}
		if _, err := os.ReadFile("manifest.json"); err != nil {
			os.Exit(22)
		}
		if err := os.WriteFile("inject.dll", []byte("bad"), 0600); err == nil {
			os.Exit(23)
		}
		if err := os.WriteFile(filepath.Join(os.Getenv("VRCFT_DATA_DIR"), "sample"), []byte("ok"), 0600); err != nil {
			os.Exit(24)
		}
		input, err := pluginruntime.OpenLoopback(context.Background())
		if err != nil {
			os.Exit(25)
		}
		if err := pluginruntime.Main(relayDriver{input}); err != nil {
			os.Exit(26)
		}
		input.Close()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRestrictedPackageSession(t *testing.T) {
	if os.Getenv("VRCFT_TEST_APPCONTAINER") != "1" {
		t.Skip("requires Windows user session")
	}
	t.Setenv("VRCFT_SECRET_CANARY", "host only")
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	addr := socket.LocalAddr().(*net.UDPAddr)
	defer socket.Close()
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
	archive := filepath.Join(t.TempDir(), "sample.zip")
	preview, err := pluginpackage.Pack(dir, archive, pluginpackage.Metadata{Mode: "restricted", UDPPort: uint16(addr.Port)})
	if err != nil {
		t.Fatal(err)
	}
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
	prefs, err := plugins.NewJSONStore(filepath.Join(t.TempDir(), "plugins.json"), 65536)
	if err != nil {
		t.Fatal(err)
	}
	api, err := plugins.NewManager(store.Catalog(base), prefs, plugins.NewProcessLauncher(), testSink{}, opts)
	if err != nil {
		t.Fatal(err)
	}
	m := api.(plugins.PackageManager)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	if err = m.InstallPackage(ctx, "sample", archive, preview.Digest, false); err != nil {
		t.Fatal(err)
	}
	s := m.List()[0]
	if !s.SupportsRestricted || s.LoopbackUDP != uint16(addr.Port) || s.NativeAuthorized {
		t.Fatal(s)
	}
	if err = m.SetRestrictedAccess(ctx, "sample", s.NativeToken); err != nil {
		t.Fatal(err)
	}
	// The port is still occupied. Failure must not retry in native mode.
	for {
		s = m.List()[0]
		if s.LastError != "" || ctx.Err() != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s.LastError != "plugins: loopback UDP port unavailable" || s.PID != 0 || !s.RestrictedAuthorized || s.NativeAuthorized {
		t.Fatalf("unexpected conflict result: %+v", s)
	}
	if err = m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	socket.Close()
	// Restart from the persisted receipt, preference and restricted grant.
	api, err = plugins.NewManager(store.Catalog(base), prefs, plugins.NewProcessLauncher(), testSink{}, opts)
	if err != nil {
		t.Fatal(err)
	}
	m = api.(plugins.PackageManager)
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	sender, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	for {
		s = m.List()[0]
		if s.State == plugins.StateRunning && s.DeviceStatus.State == pluginapi.DeviceReady {
			break
		}
		if ctx.Err() != nil || s.LastError != "" {
			t.Fatalf("restricted launch: %+v", s)
		}
		sender.Write([]byte("tracking"))
		time.Sleep(30 * time.Millisecond)
	}
	if !s.RestrictedAuthorized || s.NativeAuthorized {
		t.Fatal(s)
	}
	// A different build of the same version must obtain a new restricted
	// grant and reclaim the UDP port after the previous session stops.
	if err = os.WriteFile(filepath.Join(dir, "build.txt"), []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(t.TempDir(), "second.zip")
	updated, err := pluginpackage.Pack(dir, next, pluginpackage.Metadata{Mode: "restricted", UDPPort: uint16(addr.Port)})
	if err != nil {
		t.Fatal(err)
	}
	previous := s
	if err = m.UpdatePackage(ctx, "sample", s.NativeToken, next, updated.Digest, pluginaccess.Restricted); err != nil {
		t.Fatal(err)
	}
	for {
		s = m.List()[0]
		if s.SessionID == previous.SessionID || s.NativeToken == previous.NativeToken || !s.RestrictedAuthorized || s.NativeAuthorized || ctx.Err() != nil || s.LastError != "" {
			t.Fatalf("restricted replacement: %+v", s)
		}
		if s.State == plugins.StateRunning && s.DeviceStatus.State == pluginapi.DeviceReady {
			break
		}
		sender.Write([]byte("tracking"))
		time.Sleep(30 * time.Millisecond)
	}
	if err = m.SetNativeAccess(ctx, "sample", s.NativeToken, false); err != nil {
		t.Fatal(err)
	}
	s = m.List()[0]
	if s.Enabled || s.NativeAuthorized || s.RestrictedAuthorized || s.PID != 0 {
		t.Fatal(s)
	}
	if err = m.Enable(ctx, "sample"); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
		t.Fatal("enable after revoke", err)
	}
	if err = m.UninstallPackage(ctx, "sample", s.NativeToken); err != nil {
		t.Fatal(err)
	}
	socket, err = net.ListenUDP("udp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	socket.Close()
}
