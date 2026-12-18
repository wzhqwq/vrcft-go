package plugins

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// ConfigForm describes a closed, flat settings object. Missing keys use
// driver defaults. The manifest is never evaluated as markup or code.
type ConfigForm struct {
	Fields []ConfigField `json:"fields"`
}

type ConfigField struct {
	Key     string   `json:"key"`
	Type    string   `json:"type"`
	En      string   `json:"en-US"`
	Zh      string   `json:"zh-CN"`
	Default string   `json:"default"`
	Min     *int32   `json:"min,omitempty"`
	Max     *int32   `json:"max,omitempty"`
	Options []string `json:"options,omitempty"`
}

var configKey = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)

func (form *ConfigForm) Clone() *ConfigForm {
	if form == nil {
		return nil
	}
	fields := slices.Clone(form.Fields)
	for i := range fields {
		if fields[i].Min != nil {
			v := *fields[i].Min
			fields[i].Min = &v
		}
		if fields[i].Max != nil {
			v := *fields[i].Max
			fields[i].Max = &v
		}
		fields[i].Options = slices.Clone(fields[i].Options)
	}
	return &ConfigForm{Fields: fields}
}

func formText(s string) bool {
	return len(s) <= 128 && strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) < 0
}

func (form *ConfigForm) valid() bool {
	if form == nil {
		return true
	}
	if len(form.Fields) == 0 || len(form.Fields) > 32 {
		return false
	}
	seen := map[string]bool{}
	for _, f := range form.Fields {
		if !configKey.MatchString(f.Key) || f.Key == "constructor" || f.Key == "prototype" || seen[f.Key] || !formText(f.En) || !formText(f.Zh) {
			return false
		}
		seen[f.Key] = true
		if f.Type != "integer" && (f.Min != nil || f.Max != nil) {
			return false
		}
		if f.Type != "choice" && len(f.Options) != 0 {
			return false
		}
		switch f.Type {
		case "integer":
			if !f.validInteger(f.Default) {
				return false
			}
		case "boolean":
			if f.Default != "true" && f.Default != "false" {
				return false
			}
		case "choice":
			if len(f.Options) < 2 || len(f.Options) > 32 || !slices.Contains(f.Options, f.Default) {
				return false
			}
			for i, v := range f.Options {
				if !formText(v) || slices.Contains(f.Options[:i], v) {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func (f ConfigField) validInteger(s string) bool {
	n, err := strconv.ParseInt(s, 10, 32)
	return err == nil && strconv.FormatInt(n, 10) == s && f.Min != nil && f.Max != nil && int32(n) >= *f.Min && int32(n) <= *f.Max
}

// Accepts preserves opaque configuration for plugins without a form.
func (form *ConfigForm) Accepts(data []byte) bool {
	if form == nil || len(data) == 0 {
		return true
	}
	if !json.Valid(data) {
		return false
	}
	fields := map[string]ConfigField{}
	for _, f := range form.Fields {
		fields[f.Key] = f
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if first, _ := d.Token(); first != json.Delim('{') {
		return false
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return false
		}
		f, ok := fields[key.(string)]
		if !ok {
			return false
		}
		delete(fields, f.Key)
		value, err := d.Token()
		if err != nil {
			return false
		}
		switch v := value.(type) {
		case bool:
			if f.Type != "boolean" {
				return false
			}
		case json.Number:
			if f.Type != "integer" || !f.validInteger(v.String()) {
				return false
			}
		case string:
			if f.Type != "choice" || !slices.Contains(f.Options, v) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
