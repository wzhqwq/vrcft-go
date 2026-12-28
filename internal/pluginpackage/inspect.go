package pluginpackage

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

const (
	maxFiles      = 256
	maxFileBytes  = 128 << 20
	maxTotalBytes = 256 << 20
	maxJSONBytes  = 64 << 10
	metadataName  = "package.json"
	manifestName  = "manifest.json"
)

func inspect(path, newDir, expectedDigest string) (Preview, error) {
	archive, err := os.Open(path)
	if err != nil {
		return Preview{}, err
	}
	defer archive.Close()
	files, err := index(archive)
	if err != nil {
		return Preview{}, err
	}
	sources := make(map[string]source)
	for name, file := range files {
		sources[name] = source{int64(file.UncompressedSize64), file.Open}
	}
	result, err := validate(sources)
	if err != nil {
		return Preview{}, err
	}
	if newDir != "" {
		if result.Digest != expectedDigest {
			return Preview{}, errors.New("package changed since preview")
		}
		if err := extract(sources, newDir, expectedDigest); err != nil {
			return Preview{}, err
		}
	}
	return result, nil
}

type source struct {
	size int64
	open func() (io.ReadCloser, error)
}

func validate(files map[string]source) (Preview, error) {
	var result Preview
	hashes := make(map[string]string)
	for name, target := range map[string]any{metadataName: &result.Metadata, manifestName: &result.Manifest} {
		file := files[name]
		if file.open == nil {
			return Preview{}, plugins.ErrMissingFile
		}
		if file.size > maxJSONBytes {
			return Preview{}, fmt.Errorf("missing or oversized %s", name)
		}
		var data bytes.Buffer
		if err := readFile(file, &data); err != nil {
			return Preview{}, err
		}
		if err := decodeStrict(data.Bytes(), target); err != nil {
			return Preview{}, fmt.Errorf("%s: %w", name, err)
		}
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))
	}
	if err := result.Manifest.Validate(); err != nil {
		return Preview{}, err
	}
	meta := result.Metadata
	if meta.SchemaVersion != 1 || meta.Platform != "windows/"+runtime.GOARCH {
		return Preview{}, errors.New("unsupported schema or incompatible platform")
	}
	if (meta.Mode != "native" && meta.Mode != "restricted") || (meta.Mode == "native" && meta.UDPPort != 0) {
		return Preview{}, errors.New("invalid mode or UDP port request")
	}
	if p := result.Manifest.Permissions; p != nil && (meta.Mode != "restricted" || meta.UDPPort != p.LoopbackUDP) {
		return Preview{}, errors.New("package and manifest permissions disagree")
	}
	if len(meta.Publisher) > 256 || strings.TrimSpace(meta.Publisher) != meta.Publisher || strings.ContainsAny(meta.Publisher, "\r\n\x00") {
		return Preview{}, errors.New("invalid publisher label")
	}
	entry := result.Manifest.Entrypoint
	if files[entry].open == nil {
		return Preview{}, plugins.ErrMissingFile
	}
	if !strings.HasSuffix(strings.ToLower(entry), ".exe") {
		return Preview{}, errors.New("missing Windows executable")
	}
	for name := range meta.Files {
		if name == metadataName || files[name].open == nil {
			return Preview{}, plugins.ErrMissingFile
		}
	}
	if len(meta.Files) != len(files)-1 {
		return Preview{}, plugins.ErrUnexpectedFile
	}
	for name, file := range files {
		if name == metadataName {
			continue
		}
		if name != manifestName {
			digest := sha256.New()
			var writer io.Writer = digest
			var header prefixBuffer
			if name == entry {
				writer = io.MultiWriter(digest, &header)
			}
			if err := readFile(file, writer); err != nil {
				return Preview{}, err
			}
			if name == entry && !validExecutable(header) {
				return Preview{}, errors.New("incompatible Windows executable header")
			}
			hashes[name] = hex.EncodeToString(digest.Sum(nil))
		}
		if hashes[name] != meta.Files[name] {
			return Preview{}, fmt.Errorf("%w for %q", plugins.ErrChecksum, name)
		}
	}
	encoded, err := json.Marshal(hashes)
	if err != nil {
		return Preview{}, err
	}
	result.Digest = fmt.Sprintf("%x", sha256.Sum256(encoded))
	return result, nil
}

func index(archive *os.File) (map[string]*zip.File, error) {
	info, err := archive.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	var end [22]byte
	if !info.Mode().IsRegular() || size < 22 || size > maxTotalBytes+(2<<20) {
		return nil, errors.New("invalid ZIP size or type")
	}
	if _, err := archive.ReadAt(end[:], size-22); err != nil {
		return nil, err
	}
	order := binary.LittleEndian
	directorySize := order.Uint32(end[12:])
	if string(end[:4]) != "PK\x05\x06" || order.Uint32(end[4:]) != 0 || order.Uint16(end[20:]) != 0 ||
		order.Uint16(end[8:]) != order.Uint16(end[10:]) || order.Uint16(end[10:]) > maxFiles ||
		directorySize > 256<<10 || int64(order.Uint32(end[16:]))+int64(directorySize) != size-22 {
		return nil, errors.New("invalid or oversized ZIP directory")
	}
	reader, err := zip.NewReader(archive, size)
	if err != nil {
		return nil, err
	}
	if len(reader.File) > maxFiles {
		return nil, errors.New("too many package files")
	}
	seen := make(targets)
	files := make(map[string]*zip.File)
	var total, compressed uint64
	for _, file := range reader.File {
		if err := seen.add(file.Name); err != nil {
			return nil, err
		}
		if !file.Mode().IsRegular() || file.Flags&1 != 0 || file.UncompressedSize64 > maxFileBytes || file.CompressedSize64 > maxFileBytes+(1<<20) {
			return nil, fmt.Errorf("unsupported or oversized file %q", file.Name)
		}
		total += file.UncompressedSize64
		compressed += file.CompressedSize64
		if total > maxTotalBytes || compressed > uint64(size) {
			return nil, errors.New("uncompressed package exceeds limit")
		}
		files[file.Name] = file
	}
	return files, nil
}

func readFile(file source, target io.Writer) error {
	source, err := file.open()
	if err != nil {
		return err
	}
	defer source.Close()
	count, err := io.Copy(target, io.LimitReader(source, file.size+1))
	if err != nil {
		return err
	}
	if count != file.size {
		return errors.New("incorrect uncompressed size")
	}
	return nil
}

func extract(files map[string]source, dir, expectedDigest string) (err error) {
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for name, file := range files {
		if err = root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		output, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if err = errors.Join(readFile(file, output), output.Close()); err != nil {
			return err
		}
	}
	_, err = VerifyDirectory(dir, expectedDigest)
	return err
}
