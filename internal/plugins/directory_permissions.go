package plugins

import (
	"encoding/json"
	"os"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
)

// Older archives carry permission metadata in the package only.
func (p InstalledPlugin) restrictedPort(data []byte) (uint16, bool) {
	if m := p.Managed; m != nil && (p.Manifest.Permissions == nil || !m.Restricted) {
		return m.UDPPort, m.Restricted
	}
	return p.Manifest.RestrictedPort(data)
}

// RestrictedPort resolves the endpoint shown during review. No network access
// is requested when an explicit empty permissions object is present.
func (m Manifest) RestrictedPort(data []byte) (uint16, bool) {
	spec := m.Permissions
	if spec == nil {
		return 0, false
	}
	if spec.PortSetting == "" || len(data) == 0 {
		return spec.LoopbackUDP, true
	}
	if !m.ConfigForm.Accepts(data) {
		return 0, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return 0, false
	}
	value, ok := fields[spec.PortSetting]
	if !ok {
		return spec.LoopbackUDP, true
	}
	var port uint16
	if json.Unmarshal(value, &port) != nil || port == 0 {
		return 0, false
	}
	return port, true
}

func (p InstalledPlugin) stageFor(req pluginaccess.Request) func(string) error {
	if req.Mode != pluginaccess.Restricted {
		return nil
	}
	if m := p.Managed; m != nil {
		if !m.Restricted {
			return nil
		}
		return m.Stage
	}
	if p.Manifest.Permissions == nil {
		return nil
	}
	return func(dest string) error {
		if err := os.Mkdir(dest, 0700); err != nil {
			return err
		}
		target, err := os.OpenRoot(dest)
		if err != nil {
			return err
		}
		defer target.Close()
		digest, err := scanDirectory(p, target)
		if err != nil || digest != req.Digest {
			return pluginaccess.ErrNotAuthorized
		}
		return nil
	}
}
