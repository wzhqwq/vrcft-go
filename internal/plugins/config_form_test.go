package plugins

import (
	"errors"
	"testing"
)

func TestConfigForm(t *testing.T) {
	m := validManifest()
	min, max := int32(1), int32(65535)
	port := ConfigField{Key: "port", Type: "integer", Min: &min, Max: &max, Default: "9015", En: "Port", Zh: "端口"}
	flag := ConfigField{Key: "flag", Type: "boolean", Default: "false", En: "Flag", Zh: "开关"}
	choice := ConfigField{Key: "mode", Type: "choice", Default: "a", Options: []string{"a", "b"}, En: "Mode", Zh: "模式"}
	m.ConfigForm = &ConfigForm{Fields: []ConfigField{port, flag, choice}}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "{}", `{"port":65535,"flag":false,"mode":"b"}`} {
		if !m.ConfigForm.Accepts([]byte(v)) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"null", "[]", `{"port":0}`, `{"port":1.1}`, `{"port":"2"}`, `{"port":1,"port":2}`, `{"flag":null}`, `{"mode":"c"}`, `{"extra":1}`} {
		if m.ConfigForm.Accepts([]byte(v)) {
			t.Fatal(v)
		}
	}
	clone := m.ConfigForm.Clone()
	clone.Fields[2].Options[0] = "x"
	if choice.Options[0] != "a" {
		t.Fatal("aliased options")
	}
	for _, edit := range []func(*ConfigField){
		func(f *ConfigField) { f.Key = "__proto__" }, func(f *ConfigField) { f.Key = "flag" }, func(f *ConfigField) { f.Default = "0" }, func(f *ConfigField) { f.En = "" }, func(f *ConfigField) { f.Type = "script" },
	} {
		bad := port
		edit(&bad)
		m.ConfigForm.Fields[0] = bad
		if !errors.Is(m.Validate(), ErrInvalidManifest) {
			t.Fatal(bad)
		}
	}
}
