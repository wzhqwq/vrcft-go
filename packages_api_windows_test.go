package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
)

type packageBackend struct {
	fakePluginsBackend
	calls int
	path  string
}

func (b *packageBackend) InstallPackage(ctx context.Context, id, path, digest string, reuse bool) error {
	b.calls++
	b.path = path
	return nil
}
func TestPackageSelectionIsPrivateAndSingleUse(t *testing.T) {
	backend := &packageBackend{}
	api := newPluginsAPI(time.Now)
	api.attach(t.Context(), backend)
	defer api.close()
	source := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(source, "sample.exe"), data, 0600); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`{"schemaVersion":1,"id":"sample","name":"Example","version":"1.0.0","description":"test","protocolMin":1,"protocolMax":1,"entrypoint":"sample.exe","capabilities":1}`)
	if err = os.WriteFile(filepath.Join(source, "manifest.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "private-path.zip")
	if _, err = pluginpackage.Pack(source, path, pluginpackage.Metadata{Mode: "native"}); err != nil {
		t.Fatal(err)
	}
	api.packages.choose = func(context.Context) (string, error) { return path, nil }
	preview := api.PreviewPackage()
	wire, _ := json.Marshal(preview)
	if preview.ID != "sample" || preview.Token == "" || strings.Contains(string(wire), "private-path") || backend.calls != 0 {
		t.Fatal(string(wire))
	}
	if api.InstallPackage("unrelated", false) || !api.InstallPackage(preview.Token, false) || api.InstallPackage(preview.Token, false) || backend.calls != 1 || backend.path != path {
		t.Fatal("install not bound to a single preview")
	}
	preview = api.PreviewPackage()
	api.packages.choose = func(context.Context) (string, error) { return "", nil }
	if api.PreviewPackage().Token != "" || api.InstallPackage(preview.Token, false) {
		t.Fatal("cancel retained a previous selection")
	}
}
