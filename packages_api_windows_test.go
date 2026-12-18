package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/pluginpackage"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

type repoTransport func(*http.Request) (*http.Response, error)

func (r repoTransport) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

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
func (b *packageBackend) UpdatePackage(ctx context.Context, id, instance, path, digest string, mode pluginaccess.Mode) (bool, error) {
	b.calls++
	return instance == "old" && id == "sample" && mode == pluginaccess.Native && b.path == path, nil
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
	backend.snapshots = []plugins.RuntimeSnapshot{{ID: "sample", Version: "0.9.0", PluginSource: "local", NativeToken: "old", PackagePublisher: "First", SupportsRestricted: true, LoopbackUDP: 9015, State: plugins.StateDisabled}}
	preview = api.PreviewPackage()
	if preview.Current == nil || preview.Current.Publisher != "First" || preview.Current.LoopbackUDP != 9015 || api.InstallPackage(preview.Token, false) || api.UpdatePackage(preview.Token, "restricted") != "unchanged" || backend.calls != 1 {
		t.Fatal("invalid replacement preview or confirmation", preview)
	}
	if api.UpdatePackage(preview.Token, "native") != "updated" || api.UpdatePackage(preview.Token, "native") != "unchanged" || backend.calls != 2 {
		t.Fatal("update selection replay")
	}
	backend.snapshots[0].PluginSource = "builtin"
	if api.PreviewPackage().Issue != "conflict" {
		t.Fatal("builtin replacement allowed")
	}
	backend.snapshots = nil
	preview = api.PreviewPackage()
	api.packages.choose = func(context.Context) (string, error) { return "", nil }
	if api.PreviewPackage().Token != "" || api.InstallPackage(preview.Token, false) {
		t.Fatal("cancel retained a previous selection")
	}
	archive, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	index := fmt.Sprintf(`{"schemaVersion":1,"packages":[{"id":"sample","name":"Example","version":"1.0.0","file":"sample.zip","sha256":"%x"}]}`, sha256.Sum256(archive))
	downloads := 0
	api.packages.repository.Transport = repoTransport(func(req *http.Request) (*http.Response, error) {
		content := []byte(index)
		if req.URL.Path == "/sample.zip" {
			downloads++
			content = archive
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(content))}, nil
	})
	const url = "https://example.org/index.json"
	listing := api.ListRepository(url)
	if len(listing.Items) != 1 || downloads != 0 {
		t.Fatal(listing, downloads)
	}
	stale := listing.Items[0].Token
	listing = api.ListRepository(url)
	if api.PreviewRelease(stale).Token != "" || downloads != 0 {
		t.Fatal("stale release downloaded")
	}
	token := listing.Items[0].Token
	review := api.PreviewRelease(token)
	if review.Repository != url || review.Token == "" || api.PreviewRelease(token).Token != "" || backend.calls != 2 {
		t.Fatal(review)
	}
	temp := api.packages.pending.path
	api.DiscardPackage(review.Token)
	if _, err = os.Stat(temp); !os.IsNotExist(err) || api.InstallPackage(review.Token, false) {
		t.Fatal("discard failed", err)
	}
	review = api.PreviewRelease(api.ListRepository(url).Items[0].Token)
	if !api.InstallPackage(review.Token, false) || backend.calls != 3 {
		t.Fatal("expected explicit install")
	}
	if _, err = os.Stat(backend.path); !os.IsNotExist(err) {
		t.Fatal("left temporary download", err)
	}
	review = api.PreviewRelease(api.ListRepository(url).Items[0].Token)
	temp = api.packages.pending.path
	api.detach()
	if _, err = os.Stat(temp); review.Token == "" || !os.IsNotExist(err) {
		t.Fatal("detach failed", err)
	}
}
