package plugininstall

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
)

func TestOfflineLifecycle(t *testing.T) {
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
	manifest := []byte(`{"schemaVersion":1,"id":"sample","name":"Sample","version":"1.0.0","description":"local test","protocolMin":1,"protocolMax":1,"entrypoint":"sample.exe","capabilities":1}`)
	if err = os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	zip := filepath.Join(t.TempDir(), "sample.zip")
	preview, err := pluginpackage.Pack(dir, zip, pluginpackage.Metadata{UDPPort: 9015})
	if err != nil {
		t.Fatal(err)
	}
	gate := pluginaccess.New(t.TempDir())
	root := t.TempDir()
	reserved, err := New(root, []string{"sample"}, gate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reserved.Install(zip, preview.Digest); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	store, err := New(root, nil, gate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Install(zip, string(make([]byte, 64))); err == nil {
		t.Fatal("ignored changed archive")
	}
	receipt, err := store.Install(zip, preview.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Install(zip, preview.Digest); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err = store.Start(t.Context(), receipt, pluginaccess.Native); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
		t.Fatal(err)
	}
	request, err := store.Request(receipt, pluginaccess.Restricted)
	if err != nil || request.LoopbackUDP != 9015 {
		t.Fatal(request, err)
	}
	if err = store.Confirm(receipt, pluginaccess.Restricted); err != nil {
		t.Fatal(err)
	}
	run, err := store.Start(t.Context(), receipt, pluginaccess.Restricted)
	if err != nil {
		t.Fatal(err)
	}
	run.Close()
	if err = os.WriteFile(filepath.Join(store.path(receipt.ID), "payload", "extra.dll"), []byte("unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Start(t.Context(), receipt, pluginaccess.Restricted); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	if err = store.Uninstall(receipt); err != nil {
		t.Fatal(err)
	}
	if _, err = gate.Start(t.Context(), request); !errors.Is(err, pluginaccess.ErrNotAuthorized) {
		t.Fatal(err)
	}
	fresh, err := store.Install(zip, preview.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Uninstall(receipt); !errors.Is(err, ErrChanged) {
		t.Fatal("stale uninstall", err)
	}
	// A leftover marker for an older installation must never delete the
	// replacement, even when it has the same ID and payload digest.
	dirPath := store.path(fresh.ID)
	if err = writeRecord(dirPath, removalRecord, receipt); err != nil {
		t.Fatal(err)
	}
	if err = store.Uninstall(receipt); !errors.Is(err, ErrChanged) {
		t.Fatal("stale removal marker", err)
	}
	if err = os.Remove(filepath.Join(dirPath, removalRecord)); err != nil {
		t.Fatal(err)
	}
	if err = store.Confirm(fresh, pluginaccess.Native); err != nil {
		t.Fatal(err)
	}
	if err = store.Confirm(receipt, pluginaccess.Restricted); !errors.Is(err, ErrChanged) {
		t.Fatal("stale confirmation", err)
	}
	native, err := store.Start(t.Context(), fresh, pluginaccess.Native)
	if err != nil {
		t.Fatal(err)
	}
	native.Close()
	if fresh.Installation == receipt.Installation {
		t.Fatal("reused installation")
	}
	if err = store.Uninstall(fresh); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("residual files", entries, err)
	}
}
