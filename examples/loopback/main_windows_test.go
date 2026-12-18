package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/plugininstall"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

func TestMain(m *testing.M) {
	if os.Getenv("VRCFT_UDP_PIPE") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

type sink chan trackingmodel.TrackingFrame

func (s sink) Submit(id string, generation uint64, frame trackingmodel.TrackingFrame) {
	if id == "example.loopback" && generation == 7 {
		select {
		case s <- frame:
		default:
		}
	}
}

func TestLoopbackExample(t *testing.T) {
	if os.Getenv("VRCFT_TEST_APPCONTAINER") != "1" {
		t.Skip("requires a Windows user session")
	}
	probe, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.LocalAddr().(*net.UDPAddr)
	defer probe.Close()
	source := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"manifest.json": "manifest.json", exe: "loopback.exe"} {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(source, to), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	archive := filepath.Join(t.TempDir(), "eye.zip")
	preview, err := pluginpackage.Pack(source, archive, pluginpackage.Metadata{Mode: "restricted", UDPPort: uint16(addr.Port)})
	if err != nil {
		t.Fatal(err)
	}
	opts := plugins.DefaultOptions()
	opts.NativeGate = pluginaccess.New(t.TempDir())
	packages, err := plugininstall.New(t.TempDir(), nil, opts.NativeGate)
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
	frames := make(sink, 1)
	owner, err := plugins.NewManager(packages.Catalog(base), prefs, plugins.NewProcessLauncher(), frames, opts)
	if err != nil {
		t.Fatal(err)
	}
	m := owner.(plugins.PackageManager)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err = m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	id := preview.Manifest.ID
	if err = m.InstallPackage(ctx, id, archive, preview.Digest, false); err != nil {
		t.Fatal(err)
	}
	probe.Close()
	if err = m.SetRestrictedAccess(ctx, id, m.List()[0].NativeToken); err != nil {
		t.Fatal(err)
	}
	if err = m.UpdateSubscription(ctx, id, pluginapi.Subscription{Generation: 7, Capabilities: trackingmodel.CapabilityEye, Eye: trackingmodel.EyeValidLeftOpenness}); err != nil {
		t.Fatal(err)
	}
	if err = m.SetActive(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	sender, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	ticks := time.NewTicker(30 * time.Millisecond)
	defer ticks.Stop()
	updated := false
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("no sample: %+v", m.List())
		case <-ticks.C:
			sender.Write([]byte{153})
		case f := <-frames:
			if f.Eye.Valid != trackingmodel.EyeValidLeftOpenness {
				t.Fatal(f)
			}
			if !updated {
				if f.Eye.LeftOpenness != 0.6 || m.List()[0].ConfigForm == nil {
					t.Fatal(f)
				}
				if err = m.UpdateConfig(ctx, id, pluginapi.Config{Revision: 1, Data: []byte(`{"invert":true}`)}); err != nil {
					t.Fatal(err)
				}
				updated = true
				continue
			}
			if f.Eye.LeftOpenness == 0.6 {
				continue // A frame may already have been queued.
			}
			if f.Eye.LeftOpenness != 0.4 {
				t.Fatal(f)
			}
			// Measure shutdown independently of archive preparation and launch.
			stopCtx, stop := context.WithTimeout(t.Context(), 8*time.Second)
			defer stop()
			if err = m.UninstallPackage(stopCtx, id, m.List()[0].NativeToken); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
}
