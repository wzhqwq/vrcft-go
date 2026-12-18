package pluginaccess

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func fixture() Request {
	return Request{PluginID: "tracker", Installation: "install-1", Digest: sha256.Sum256([]byte("v1")), Mode: Restricted, LoopbackUDP: 9015}
}

func TestCrashPauseRequiresFreshApproval(t *testing.T) {
	dir := t.TempDir()
	g := New(dir)
	req := fixture()
	if err := g.Confirm(req); err != nil {
		t.Fatal(err)
	}
	stale := req
	stale.Installation = "other"
	if err := g.Pause(stale); err == nil || g.Check(req) != nil {
		t.Fatal("stale request paused current installation")
	}
	if err := g.Pause(req); err != nil {
		t.Fatal(err)
	}
	g = New(dir)
	if !errors.Is(g.Check(req), ErrPaused) || errors.Is(g.Check(stale), ErrPaused) {
		t.Fatal("pause must match exactly")
	}
	if _, err := g.Start(t.Context(), req); !errors.Is(err, ErrNotAuthorized) {
		t.Fatal(err)
	}
	if err := g.Confirm(req); err != nil || g.Check(req) != nil {
		t.Fatal(err)
	}
	if err := g.Revoke(req.PluginID); err != nil || errors.Is(g.Check(req), ErrPaused) {
		t.Fatal(err)
	}
}

func TestAuthorizationIsExplicitAndBoundToInstallation(t *testing.T) {
	dir := t.TempDir()
	gate := New(dir)
	req := fixture()
	ctx := context.Background()
	if _, err := gate.Start(ctx, req); !errors.Is(err, ErrNotAuthorized) {
		t.Fatal(err)
	}
	if err := gate.Confirm(req); err != nil {
		t.Fatal(err)
	}
	gate = New(dir)
	for _, change := range []func(*Request){
		func(r *Request) { r.PluginID = "other" },
		func(r *Request) { r.Installation = "install-2" },
		func(r *Request) { r.Digest = sha256.Sum256([]byte("v2")) },
		func(r *Request) { r.Mode = Native; r.LoopbackUDP = 0 },
		func(r *Request) { r.LoopbackUDP++ },
	} {
		next := req
		change(&next)
		if _, err := gate.Start(ctx, next); !errors.Is(err, ErrNotAuthorized) {
			t.Fatalf("%+v: %v", next, err)
		}
	}
	first, err := gate.Start(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	native := req
	native.Mode = Native
	native.LoopbackUDP = 0
	if err := gate.Confirm(native); err != nil {
		t.Fatal(err)
	}
	if first.Err() == nil {
		t.Fatal("replaced grant still active")
	}
	run, err := gate.Start(ctx, native)
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.Revoke(req.PluginID); err != nil {
		t.Fatal(err)
	}
	if run.Err() == nil {
		t.Fatal("revoked session still active")
	}
	if _, err := New(dir).Start(ctx, native); !errors.Is(err, ErrNotAuthorized) {
		t.Fatal(err)
	}
}

func TestLoopbackGrantAndRevocation(t *testing.T) {
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
	probe, err := net.ListenUDP("udp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	target := probe.LocalAddr().(*net.UDPAddr)
	req := fixture()
	req.LoopbackUDP = uint16(target.Port)
	gate := New(t.TempDir())
	if err := gate.Confirm(req); err != nil {
		t.Fatal(err)
	}
	run, err := gate.Start(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run.Listen(); err == nil {
		t.Fatal("occupied port accepted")
	}
	probe.Close()
	packets, err := run.Listen()
	if err != nil {
		t.Fatal(err)
	}
	sender, err := net.DialUDP("udp4", nil, target)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	if _, err := sender.Write([]byte("sample")); err != nil {
		t.Fatal(err)
	}
	select {
	case packet := <-packets:
		if string(packet) != "sample" {
			t.Fatal(packet)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing packet")
	}
	if err := gate.Revoke(req.PluginID); err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-packets:
		if ok {
			t.Fatal("listener still active")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("listener not stopped")
	}
	again, err := net.ListenUDP("udp4", target)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}

func TestPacketBudget(t *testing.T) {
	var b budget
	now := time.Now()
	for range maxPackets {
		if !b.allow(now, 1) {
			t.Fatal("early drop")
		}
	}
	if b.allow(now, 1) {
		t.Fatal("packet limit exceeded")
	}
	now = now.Add(time.Second)
	if !b.allow(now, maxBytes) || b.allow(now, 1) {
		t.Fatal("byte limit not enforced")
	}
}

func TestGrantFailClosed(t *testing.T) {
	gate := New(t.TempDir())
	req := fixture()
	for _, mode := range []Mode{"", "unknown", Native} {
		invalid := req
		invalid.Mode = mode // Native cannot request the restricted UDP broker.
		if !errors.Is(gate.Confirm(invalid), ErrNotAuthorized) {
			t.Fatalf("accepted invalid mode or permission combination %q", mode)
		}
	}
	req.LoopbackUDP = 0
	if err := gate.Confirm(req); err != nil {
		t.Fatal(err)
	}
	run, err := gate.Start(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := run.Listen(); !errors.Is(err, ErrNotAuthorized) {
		t.Fatal("port was not approved")
	}
	if _, err := gate.Start(t.Context(), req); err == nil {
		t.Fatal("concurrent session allowed")
	}
	run.Close()
	if err := os.WriteFile(gate.path(req.PluginID), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.Start(t.Context(), req); !errors.Is(err, ErrNotAuthorized) {
		t.Fatal("corrupt grant accepted")
	}
}
