package pluginpackage

import (
	"errors"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

type Metadata struct {
	SchemaVersion int               `json:"schemaVersion"`
	Platform      string            `json:"platform"`
	Mode          string            `json:"mode"`
	UDPPort       uint16            `json:"udpPort,omitempty"`
	Publisher     string            `json:"publisher,omitempty"`
	Files         map[string]string `json:"files"`
}

type Preview struct {
	Manifest plugins.Manifest `json:"manifest"`
	Metadata Metadata         `json:"metadata"`
	Digest   string           `json:"digest"`
}

func Inspect(path string) (Preview, error) { return inspect(path, "", "") }

func Extract(path, newDir, expectedDigest string) (Preview, error) {
	if newDir == "" {
		return Preview{}, errors.New("missing extraction directory")
	}
	return inspect(path, newDir, expectedDigest)
}
