package pluginpackage

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const manifest = `{"schemaVersion":1,"id":"example","name":"Example","description":"Example input","version":"1.0.0","protocolMin":1,"protocolMax":1,"entrypoint":"bin/plugin.exe","capabilities":1}`

func fixture(test *testing.T) string {
	test.Helper()
	dir := test.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		test.Fatal(err)
	}
	header := make([]byte, 512)
	copy(header, "MZ")
	header[60] = 64
	copy(header[64:], "PE")
	binary.LittleEndian.PutUint16(header[68:], map[string]uint16{"amd64": 0x8664, "arm64": 0xaa64, "386": 0x14c}[runtime.GOARCH])
	header[86] = 2
	header[88] = 11
	header[89] = 2
	if runtime.GOARCH == "386" {
		header[89] = 1
	}
	for name, data := range map[string][]byte{manifestName: []byte(manifest), "bin/plugin.exe": header, "data.txt": []byte("original")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			test.Fatal(err)
		}
	}
	return dir
}

func TestPackagePermissionAgreement(t *testing.T) {
	dir := fixture(t)
	data := strings.TrimSuffix(manifest, "}") + `,"permissions":{"loopbackUDP":9015}}`
	if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	for _, meta := range []Metadata{{Mode: "native"}, {Mode: "restricted", UDPPort: 9016}, {Mode: "restricted", UDPPort: 9015}} {
		_, err := Pack(dir, filepath.Join(t.TempDir(), "plugin.zip"), meta)
		if (err == nil) != (meta.UDPPort == 9015) {
			t.Fatal(meta, err)
		}
	}
}

func TestPackageConfigForm(t *testing.T) {
	dir := fixture(t)
	fields := `,"configForm":{"fields":[
		{"key":"gain","type":"integer","min":0,"max":10,"default":"5","en-US":"Gain","zh-CN":"增益"},
		{"key":"invert","type":"boolean","default":"false","en-US":"Invert","zh-CN":"反转"},
		{"key":"mode","type":"choice","options":["a","b"],"default":"a","en-US":"Mode","zh-CN":"模式"}
	]}}`
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(strings.TrimSuffix(manifest, "}")+s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(fields)
	archive := filepath.Join(t.TempDir(), "example.zip")
	result, err := Pack(dir, archive, Metadata{Mode: "native"})
	if err != nil || result.Manifest.ConfigForm == nil || len(result.Manifest.ConfigForm.Fields) != 3 {
		t.Fatalf("valid form failed to pack: %v", err)
	}
	write(strings.Replace(fields, `"min":0,`, "", 1))
	if _, err := Pack(dir, filepath.Join(t.TempDir(), "bad.zip"), Metadata{Mode: "native"}); err == nil {
		t.Fatal("missing lower bound accepted")
	}
}

func TestPreviewExtractVerify(test *testing.T) {
	dir := fixture(test)
	output := test.TempDir()
	archive := filepath.Join(output, "example.zip")
	metadata := Metadata{UDPPort: 9015, Publisher: "Example"}
	result, err := Pack(dir, archive, metadata)
	if err != nil {
		test.Fatal(err)
	}
	if result.Manifest.ID != "example" || result.Metadata.Mode != "restricted" || result.Metadata.UDPPort != 9015 || len(result.Digest) != 64 {
		test.Fatal(result)
	}
	second, err := Pack(dir, filepath.Join(output, "other.zip"), metadata)
	if err != nil || second.Digest != result.Digest {
		test.Fatalf("non-deterministic digest: %v", err)
	}
	changed, err := Pack(dir, filepath.Join(output, "changed.zip"), Metadata{Mode: "native"})
	if err != nil || changed.Digest == result.Digest {
		test.Fatalf("metadata digest: %v", err)
	}
	target := filepath.Join(output, "install")
	if _, err := Extract(archive, target, changed.Digest); err == nil {
		test.Fatal("accepted mismatched digest")
	}
	if _, err := Extract(archive, target, result.Digest); err != nil {
		test.Fatal(err)
	}
	if err := Stage(target, filepath.Join(output, "copy"), result.Digest); err != nil {
		test.Fatal(err)
	}
	if _, err := Extract(archive, target, result.Digest); err == nil {
		test.Fatal("overwrote existing target")
	}
	if err := os.WriteFile(filepath.Join(target, "data.txt"), []byte("modified"), 0600); err != nil {
		test.Fatal(err)
	}
	badCopy := filepath.Join(output, "changed-copy")
	if err := Stage(target, badCopy, result.Digest); err == nil {
		test.Fatal("staged changed package")
	}
	if _, err := os.Lstat(badCopy); !os.IsNotExist(err) {
		test.Fatal("left failed copy", err)
	}
	if _, err := VerifyDirectory(target, result.Digest); err == nil || !strings.Contains(err.Error(), "checksum") {
		test.Fatalf("did not detect tampering: %v", err)
	}
}

func TestRejectUnsafeArchive(test *testing.T) {
	for _, name := range []string{"../escape", "C:/path", "/path", `dir\file`, "file:ads", "aux.txt", "com1", "A.", "a ", "a//b", "ABCD~1.DLL", "a/b/c/d/e/f/g/h/i", "manifest.json", "MANIFEST.JSON", "manifest.json/sub", "link", "many", "huge"} {
		archive, err := os.CreateTemp(test.TempDir(), "*.zip")
		if err != nil {
			test.Fatal(err)
		}
		writer := zip.NewWriter(archive)
		if _, err := writer.Create(manifestName); err != nil {
			test.Fatal(err)
		}
		header := zip.FileHeader{Name: name}
		if name == "link" {
			header.SetMode(os.ModeSymlink | 0777)
		}
		if name == "huge" {
			header.UncompressedSize64 = maxFileBytes + 1
		}
		if _, err := writer.CreateRaw(&header); err != nil {
			test.Fatal(err)
		}
		if name == "many" {
			for index := range maxFiles {
				if _, err := writer.Create(fmt.Sprint(index)); err != nil {
					test.Fatal(err)
				}
			}
		}
		if err := writer.Close(); err != nil {
			test.Fatal(err)
		}
		if _, err := index(archive); err == nil {
			test.Errorf("accepted %q", name)
		}
		archive.Close()
	}
}

func TestRejectInvalidPackage(test *testing.T) {
	dir := fixture(test)
	output := filepath.Join(test.TempDir(), "invalid.zip")
	for _, meta := range []Metadata{{Mode: "other"}, {Mode: "native", UDPPort: 12}, {Publisher: "spoof\ntext"}} {
		if _, err := Pack(dir, output, meta); err == nil {
			test.Error("accepted invalid metadata")
		}
	}
	for _, invalid := range []string{manifest + "{}", `{"id":"other",` + manifest[1:], `{"extra":true,` + manifest[1:], strings.Replace(manifest, `"id"`, `"ID"`, 1), strings.Replace(manifest, `"protocolMin":1`, `"protocolMin":2`, 1), strings.Replace(manifest, "plugin.exe", "missing.exe", 1)} {
		if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(invalid), 0600); err != nil {
			test.Fatal(err)
		}
		if _, err := Pack(dir, output, Metadata{}); err == nil {
			test.Errorf("accepted %s", invalid)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			test.Fatal("retained invalid output")
		}
	}
}
