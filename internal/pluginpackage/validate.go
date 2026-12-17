package pluginpackage

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"
)

var componentPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
var devicePattern = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)

type targets map[string]string

func validPath(name string) error {
	parts := strings.Split(name, "/")
	if len(name) > 180 || len(parts) > 8 {
		return errors.New("package path exceeds limit")
	}
	for _, part := range parts {
		if !componentPattern.MatchString(part) || strings.HasSuffix(part, ".") || devicePattern.MatchString(part) {
			return fmt.Errorf("unsafe package path %q", name)
		}
	}
	return nil
}

func (seen targets) add(name string) error {
	if err := validPath(name); err != nil {
		return err
	}
	parts := strings.Split(name, "/")
	for index := range parts {
		prefix := strings.Join(parts[:index+1], "/")
		key := strings.ToLower(prefix)
		directory := index < len(parts)-1
		if directory {
			prefix += "/"
		}
		if previous, exists := seen[key]; exists && (!directory || previous != prefix) {
			return fmt.Errorf("conflicting package path %q", name)
		}
		seen[key] = prefix
	}
	return nil
}

func decodeStrict(data []byte, target any) error {
	if !utf8.Valid(data) {
		return errors.New("invalid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	canonical, err := json.Marshal(target)
	if err != nil {
		return err
	}
	var input, normalized any
	if err := json.Unmarshal(data, &input); err != nil {
		return err
	}
	if err := json.Unmarshal(canonical, &normalized); err != nil {
		return err
	}
	if !reflect.DeepEqual(input, normalized) {
		return errors.New("noncanonical fields or missing values")
	}
	return checkKeys(json.NewDecoder(bytes.NewReader(data)))
}

func checkKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return nil
	}
	keys := make(map[string]bool)
	for decoder.More() {
		if token == json.Delim('{') {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			if keys[key.(string)] {
				return fmt.Errorf("duplicate JSON key %q", key)
			}
			keys[key.(string)] = true
		}
		if err := checkKeys(decoder); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

type prefixBuffer []byte

func (buffer *prefixBuffer) Write(data []byte) (int, error) {
	*buffer = append(*buffer, data[:min(len(data), maxJSONBytes-len(*buffer))]...)
	return len(data), nil
}

func validExecutable(header []byte) bool {
	if len(header) < 64 || string(header[:2]) != "MZ" {
		return false
	}
	order := binary.LittleEndian
	offset := order.Uint32(header[60:])
	if offset < 64 || offset > uint32(len(header)-26) {
		return false
	}
	coff := header[offset:]
	machine := map[string]uint16{"amd64": 0x8664, "arm64": 0xaa64, "386": 0x14c}[runtime.GOARCH]
	magic := uint16(0x20b)
	if runtime.GOARCH == "386" {
		magic = 0x10b
	}
	return machine != 0 && string(coff[:4]) == "PE\x00\x00" && order.Uint16(coff[4:]) == machine && order.Uint16(coff[22:])&0x2002 == 2 && order.Uint16(coff[24:]) == magic
}
