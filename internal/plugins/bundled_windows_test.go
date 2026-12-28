package plugins

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/pkg/osc"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

// Exercise the actual binaries, not a mock driver. Only the hardware packets
// are simulated. The relay port is allocated separately for each test.
func TestBundledRestrictedUDP(t *testing.T) {
	for _, id := range []string{"steamlink", "pico-connect"} {
		t.Run(id, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, id)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join("..", "..", "plugins", id, "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, id+"-plugin.exe"), "./cmd/"+id+"-plugin")
			build.Dir = filepath.Join("..", "..")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v", out, err)
			}
			addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
			probe, err := net.ListenUDP("udp4", addr)
			if err != nil {
				t.Fatal(err)
			}
			addr = probe.LocalAddr().(*net.UDPAddr)
			probe.Close()
			options := DefaultOptions()
			options.NativeGate = pluginaccess.New(t.TempDir())
			sink := &integrationFrameSink{frames: make(chan integrationFrame, 8)}
			api, err := NewManager(newCatalog(t, root), newManagerTestStore(emptyPluginSettings()), NewProcessLauncher(), sink, options)
			if err != nil {
				t.Fatal(err)
			}
			m := api.(*pluginManager)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			if err = m.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer m.Close(context.Background())
			if err = m.UpdateConfig(ctx, id, pluginapi.Config{Revision: 1, Data: []byte(fmt.Sprintf(`{"listenPort":%d}`, addr.Port))}); err != nil {
				t.Fatal(err)
			}
			s, ok := m.Get(id)
			if !ok || !s.SupportsRestricted || int(s.LoopbackUDP) != addr.Port || s.NativeAuthorized || s.RestrictedAuthorized {
				t.Fatal(s)
			}
			if err = m.SetRestrictedAccess(ctx, id, s.NativeToken); err != nil {
				t.Fatal(err)
			}
			if err = m.UpdateSubscription(ctx, id, pluginapi.Subscription{Generation: 1, Capabilities: trackingmodel.CapabilityExpression, Expressions: trackingmodel.ExpressionMaskOf(trackingmodel.ExpressionJawOpen)}); err != nil {
				t.Fatal(err)
			}
			if err = m.SetActive(ctx, id, true); err != nil {
				t.Fatal(err)
			}
			payload := make([]byte, 912)
			payload[2] = 2
			if id == "steamlink" {
				payload, err = osc.MarshalMessage(osc.Message{Address: "/sl/xrfb/facew/JawDrop", Args: []osc.Value{{Kind: osc.ValueFloat32, F32: 0.4}}})
				if err != nil {
					t.Fatal(err)
				}
			}
			sender, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer sender.Close()
			ticker := time.NewTicker(20 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					s, _ = m.Get(id)
					t.Fatalf("no restricted frame: %+v", s)
				case <-ticker.C:
					if _, err = sender.WriteToUDP(payload, addr); err != nil {
						t.Fatal(err)
					}
				case f := <-sink.frames:
					s, _ = m.Get(id)
					if f.pluginID != id || f.frame.Expressions.Valid != trackingmodel.ExpressionMaskOf(trackingmodel.ExpressionJawOpen) || !s.RestrictedAuthorized || s.NativeAuthorized {
						t.Fatal(s, f)
					}
					if err = m.SetNativeAccess(ctx, id, s.NativeToken, false); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
		})
	}
}
