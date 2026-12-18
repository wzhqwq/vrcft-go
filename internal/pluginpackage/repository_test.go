package pluginpackage

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryBoundary(t *testing.T) {
	for _, s := range []string{"http://example.org/index.json", "https://user@example.org/index.json", "https://example.org:3000/index.json", "https://example.org/index.json?key=token", "https://example.org/index.json#x", "https://localhost/index.json", "https://127.0.0.1/index.json", "https://example.org/a/../index.json"} {
		if _, err := repositoryURL(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{"::1", "::ffff:127.0.0.1", "169.254.169.254", "10.0.0.1", "100.64.0.1", "fc00::1", "0.0.0.1", "64:ff9b::a00:1", "198.18.0.1"} {
		if publicAddress(netip.MustParseAddr(s)) {
			t.Error(s)
		}
	}
	if !publicAddress(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("public address blocked")
	}
}

func TestBuildIndex(t *testing.T) {
	dir := t.TempDir()
	zip := filepath.Join(dir, "sample.zip")
	if _, err := Pack(fixture(t), zip, Metadata{Mode: "native"}); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "index.json")
	if err := WriteIndex(index, []string{zip, zip}); err == nil {
		t.Fatal("accepted duplicate release")
	}
	if err := WriteIndex(index, []string{zip}); err != nil {
		t.Fatal(err)
	}
	if err := WriteIndex(index, []string{zip}); err == nil {
		t.Fatal("overwrote index")
	}
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	var parsed repositoryIndex
	if err = decodeStrict(data, &parsed); err != nil || len(parsed.Packages) != 1 {
		t.Fatal(err)
	}
	archive, _ := os.ReadFile(zip)
	if parsed.Packages[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256(archive)) {
		t.Fatal("wrong ZIP hash")
	}
}

func TestRepositoryReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.zip")
	preview, err := Pack(fixture(t), path, Metadata{Mode: "native"})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := preview.Manifest
	index := fmt.Sprintf(`{"schemaVersion":1,"packages":[{"id":%q,"name":%q,"version":%q,"file":"sample.zip","sha256":"%x"}]}`, m.ID, m.Name, m.Version, sha256.Sum256(archive))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repo/index.json":
			fmt.Fprint(w, index)
		case "/repo/sample.zip":
			w.Write(archive)
		case "/redirect.json":
			http.Redirect(w, r, "/repo/index.json", 302)
		case "/large.json":
			fmt.Fprint(w, strings.Repeat(" ", (1<<20)+1)+index)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	transport := server.Client().Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	defer transport.CloseIdleConnections()
	repo := Repository{Transport: transport}
	const root = "https://example.com/"
	for _, file := range []string{"redirect.json", "large.json", "missing.json"} {
		if _, err = repo.List(t.Context(), root+file); err == nil {
			t.Fatal(file)
		}
	}
	entries, err := repo.List(t.Context(), root+"repo/index.json")
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	temp := t.TempDir()
	for _, change := range []func(*Release){
		func(r *Release) { r.SHA256 = strings.Repeat("0", 64) },
		func(r *Release) { r.Version = "different" },
		func(r *Release) { r.File = "../sample.zip" },
	} {
		bad := entries[0]
		change(&bad)
		if _, _, err = repo.Download(t.Context(), bad, temp); err == nil {
			t.Fatal(bad)
		}
	}
	if files, _ := os.ReadDir(temp); len(files) != 0 {
		t.Fatal(files)
	}
	local, verified, err := repo.Download(t.Context(), entries[0], temp)
	if err != nil || verified.Digest != preview.Digest || filepath.Dir(local) != temp {
		t.Fatal(err, local)
	}
}
