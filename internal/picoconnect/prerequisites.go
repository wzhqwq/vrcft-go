package picoconnect

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// CheckSetup checks both prerequisites independently, without starting the driver.
func CheckSetup() (process, protocol string) {
	process, protocol = "unknown", "unknown"
	if running, err := picoConnectRunning(); err == nil {
		process = "stopped"
		if running {
			process = "running"
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		protocol, _ = transferSetting(filepath.Join(dir, "PICO Connect", "settings.json"))
	}
	return
}

func checkPrerequisites() string {
	running, err := picoConnectRunning()
	if err != nil {
		return "Cannot check whether PICO Connect is running: " + err.Error()
	}
	if !running {
		return "Start PICO Connect to enable face tracking"
	}
	appData := os.Getenv("APPDATA")
	if appData == "" {
		appData, err = os.UserConfigDir()
		if err != nil {
			return "Cannot locate PICO Connect settings: " + err.Error()
		}
	}
	return checkTransferSetting(filepath.Join(appData, "PICO Connect", "settings.json"))
}

func checkTransferSetting(path string) string {
	_, warning := transferSetting(path)
	return warning
}

func transferSetting(path string) (string, string) {
	file, err := os.Open(path)
	if err != nil {
		return "unknown", "Cannot read PICO Connect settings.json"
	}
	defer file.Close()
	const maxSettingsBytes = 4 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxSettingsBytes+1))
	if err != nil || len(data) > maxSettingsBytes {
		return "unknown", "Cannot read PICO Connect settings.json"
	}
	var settings struct {
		Lab struct {
			Protocol *int `json:"faceTrackingTransferProtocol"`
		} `json:"lab"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return "unknown", "Cannot parse PICO Connect settings.json: " + err.Error()
	}
	if settings.Lab.Protocol == nil {
		return "change", "Set lab.faceTrackingTransferProtocol to 2 in PICO Connect settings.json"
	}
	if *settings.Lab.Protocol != 2 {
		return "change", fmt.Sprintf("PICO Connect lab.faceTrackingTransferProtocol is %d; set it to 2 and restart PICO Connect", *settings.Lab.Protocol)
	}
	return "ready", ""
}
