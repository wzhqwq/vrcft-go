package main

import (
	"github.com/wzhqwq/vrcft-go/internal/picoconnect"
	"github.com/wzhqwq/vrcft-go/internal/steamlink"
)

// DeviceCheck exposes only setup hints. Never return vendor settings, paths or process names.
type DeviceCheck struct {
	Port     int    `json:"port"`
	Process  string `json:"process"`
	Protocol string `json:"protocol"`
}

func (api *PluginsAPI) CheckDevice(id string) DeviceCheck {
	if id != "steamlink" && id != "pico-connect" {
		return DeviceCheck{}
	}
	cmd, err := api.admit(id)
	if err != nil {
		return DeviceCheck{}
	}
	defer cmd.release()
	p, ok := findPluginSnapshot(cmd.backend.Plugins(), id)
	if !ok || p.PluginSource != "builtin" {
		return DeviceCheck{}
	}
	config, ok := cmd.backend.PluginConfig(id)
	if !ok {
		return DeviceCheck{}
	}
	if id == "steamlink" {
		return DeviceCheck{Port: steamlink.ConfiguredPort(config.Data)}
	}
	process, protocol := picoconnect.CheckSetup()
	return DeviceCheck{Port: picoconnect.ConfiguredPort(config.Data), Process: process, Protocol: protocol}
}
