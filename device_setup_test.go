package main

import (
	"context"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
)

func TestDeviceCheckUsesOnlyBundledConfig(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	for _, tc := range []struct {
		id, source, config string
		port               int
	}{
		{"steamlink", "builtin", "", 9015},
		{"steamlink", "builtin", `{"listenPort":9111}`, 9111},
		{"steamlink", "builtin", `{"listenPort":-1}`, 0},
		{"steamlink", "local", "", 0},
		{"pico-connect", "builtin", "", 29765},
		{"vendor", "builtin", "", 0},
	} {
		fake := &fakePluginsBackend{snapshots: []plugins.RuntimeSnapshot{{ID: tc.id, PluginSource: tc.source}}, configs: map[string]pluginapi.Config{tc.id: {Data: []byte(tc.config)}}}
		api := attachedPluginsAPI(t, context.Background(), fake)
		if got := api.CheckDevice(tc.id); got.Port != tc.port {
			t.Errorf("%+v got %+v", tc, got)
		}
	}
}
