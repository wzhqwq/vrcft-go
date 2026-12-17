package pluginpackage

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"runtime"
	"slices"
)

// Stage copies bounded, regular files into a fresh directory and verifies
// the copy before any plugin process can access it.
func Stage(dir, dest, expectedDigest string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := scan(root)
	if err != nil {
		return err
	}
	return extract(files, dest, expectedDigest)
}

func VerifyDirectory(dir, expectedDigest string) (Preview, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Preview{}, err
	}
	defer root.Close()
	files, err := scan(root)
	if err != nil {
		return Preview{}, err
	}
	result, err := validate(files)
	if err != nil {
		return Preview{}, err
	}
	if expectedDigest != result.Digest {
		return Preview{}, errors.New("installed package changed")
	}
	return result, nil
}

func Pack(dir, output string, metadata Metadata) (Preview, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Preview{}, err
	}
	defer root.Close()
	files, err := scan(root)
	if err != nil {
		return Preview{}, err
	}
	if _, exists := files[metadataName]; exists {
		return Preview{}, errors.New("package.json is generated; remove it from input")
	}
	target, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Preview{}, err
	}
	success := false
	defer func() {
		if !success {
			os.Remove(output)
		}
	}()
	writer := zip.NewWriter(target)
	if err := errors.Join(writeArchive(writer, files, metadata), writer.Close(), target.Close()); err != nil {
		return Preview{}, err
	}
	result, err := Inspect(output)
	success = err == nil
	return result, err
}

func writeArchive(writer *zip.Writer, files map[string]source, metadata Metadata) error {
	metadata.SchemaVersion = 1
	metadata.Platform = "windows/" + runtime.GOARCH
	if metadata.Mode == "" {
		metadata.Mode = "restricted"
	}
	metadata.Files = make(map[string]string)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		output, err := writer.Create(name)
		if err != nil {
			return err
		}
		digest := sha256.New()
		if err := readFile(files[name], io.MultiWriter(output, digest)); err != nil {
			return err
		}
		metadata.Files[name] = hex.EncodeToString(digest.Sum(nil))
	}
	output, err := writer.Create(metadataName)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(metadata)
}

func scan(root *os.Root) (map[string]source, error) {
	files := make(map[string]source)
	seen := make(targets)
	var total int64
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if entry.IsDir() {
			return validPath(name)
		}
		if err := seen.add(name); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > maxFileBytes || len(files) >= maxFiles {
			return errors.New("unsupported file or package limit exceeded")
		}
		total += info.Size()
		if total > maxTotalBytes {
			return errors.New("package exceeds limit")
		}
		files[name] = source{info.Size(), func() (io.ReadCloser, error) { return root.Open(name) }}
		return nil
	})
	return files, err
}
