package main

import (
	"errors"
	"math"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/wzhqwq/vrcft-go/internal/plugins"
	"github.com/wzhqwq/vrcft-go/internal/userconfig"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

const (
	maxPublicPluginIDBytes          = 256
	maxPublicPluginNameBytes        = 256
	maxPublicPluginDescriptionBytes = 4096
	maxPublicPluginVersionBytes     = 256
	maxPublicPluginListEntries      = 1024
)

var publicPluginIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

const (
	ProblemValidation          = "validation"
	ProblemConflict            = "conflict"
	ProblemNotFound            = "not_found"
	ProblemUnavailable         = "unavailable"
	ProblemUnsupportedPlatform = "unsupported_platform"
	ProblemTimeout             = "timeout"
	ProblemInternal            = "internal"
)

type Problem struct {
	Code            string `json:"code"`
	Message         string `json:"message"`
	Field           string `json:"field,omitempty"`
	CurrentRevision uint64 `json:"currentRevision,omitempty"`
}

// RuntimeResponse is the Wails-safe status snapshot for the runtime module.
type RuntimeResponse struct {
	Revision          uint64                 `json:"revision"`
	UpdatedAt         time.Time              `json:"updatedAt"`
	Phase             string                 `json:"phase"`
	PlatformSupported bool                   `json:"platformSupported"`
	Application       *RuntimeApplicationDTO `json:"application,omitempty"`
	Problem           *Problem               `json:"problem,omitempty"`
}

type RuntimeApplicationDTO struct {
	Lifecycle           string                    `json:"lifecycle"`
	AvatarID            string                    `json:"avatarId"`
	AvatarName          string                    `json:"avatarName"`
	PlanGeneration      uint64                    `json:"planGeneration"`
	PlanStatus          string                    `json:"planStatus"`
	PlanSource          string                    `json:"planSource"`
	PlanParameters      []ParameterDriveDTO       `json:"planParameters"`
	ConfigPath          string                    `json:"configPath"`
	ConfigID            string                    `json:"configId"`
	GenerationExhausted bool                      `json:"generationExhausted"`
	OSC                 RuntimeOSCDTO             `json:"osc"`
	PluginFailures      []PluginControlFailureDTO `json:"pluginFailures"`
	PlanError           string                    `json:"planError,omitempty"`
	RuntimeError        string                    `json:"runtimeError,omitempty"`
}

type ParameterDriveDTO struct {
	Name   string `json:"name"`
	Driven bool   `json:"driven"`
}

type RuntimeOSCDTO struct {
	Running    bool         `json:"running"`
	Connected  bool         `json:"connected"`
	HasTarget  bool         `json:"hasTarget"`
	TargetMode string       `json:"targetMode"`
	Target     OSCTargetDTO `json:"target"`
	LastError  string       `json:"lastError,omitempty"`
}

type OSCTargetDTO struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type PluginControlFailureDTO struct {
	PluginID  string `json:"pluginId"`
	Operation string `json:"operation"`
	Message   string `json:"message"`
}

type PluginListResponse struct {
	SafeMode  bool        `json:"safeMode,omitempty"`
	Revision  uint64      `json:"revision"`
	UpdatedAt time.Time   `json:"updatedAt"`
	Plugins   []PluginDTO `json:"plugins"`
	Problem   *Problem    `json:"problem,omitempty"`
}

type PluginDTO struct {
	CrashPaused          bool                      `json:"crashPaused,omitempty"`
	PauseFailed          bool                      `json:"pauseFailed,omitempty"`
	CleanupPending       bool                      `json:"cleanupPending,omitempty"`
	Repository           string                    `json:"repository,omitempty"`
	HasConfigForm        bool                      `json:"hasConfigForm,omitempty"`
	ConfigurablePort     bool                      `json:"configurablePort,omitempty"`
	SupportsRestricted   bool                      `json:"supportsRestricted,omitempty"`
	RestrictedAuthorized bool                      `json:"restrictedAuthorized,omitempty"`
	LoopbackUDP          uint16                    `json:"loopbackUDP,omitempty"`
	NativeToken          string                    `json:"nativeToken,omitempty"`
	NativeAuthorized     bool                      `json:"nativeAuthorized,omitempty"`
	NativeUnavailable    bool                      `json:"nativeUnavailable,omitempty"`
	PluginSource         string                    `json:"pluginSource,omitempty"`
	ID                   string                    `json:"id"`
	Name                 string                    `json:"name"`
	Description          string                    `json:"description"`
	Version              string                    `json:"version"`
	Capabilities         []string                  `json:"capabilities"`
	Enabled              bool                      `json:"enabled"`
	Active               bool                      `json:"active"`
	State                string                    `json:"state"`
	ConfigRevision       uint64                    `json:"configRevision"`
	FrameRate            float64                   `json:"frameRate"`
	ConsecutiveFailures  int                       `json:"consecutiveFailures"`
	RestartCount         int                       `json:"restartCount"`
	StartedAt            *time.Time                `json:"startedAt,omitempty"`
	LastHeartbeatAt      *time.Time                `json:"lastHeartbeatAt,omitempty"`
	LastFrameAt          *time.Time                `json:"lastFrameAt,omitempty"`
	NextRestartAt        *time.Time                `json:"nextRestartAt,omitempty"`
	InstalledAt          time.Time                 `json:"installedAt"`
	LastEnabledAt        *time.Time                `json:"lastEnabledAt,omitempty"`
	LastError            string                    `json:"lastError,omitempty"`
	DeviceStatus         *PluginDeviceStatusDTO    `json:"deviceStatus,omitempty"`
	Troubleshooting      *PluginTroubleshootingDTO `json:"troubleshooting,omitempty"`
}

type PluginDeviceStatusDTO struct {
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

type PluginTroubleshootingDTO struct {
	EnUS []string `json:"en-US"`
	ZhCN []string `json:"zh-CN"`
}

type PluginConfigResponse struct {
	Form           *plugins.ConfigForm `json:"form,omitempty"`
	Revision       uint64              `json:"revision"`
	UpdatedAt      time.Time           `json:"updatedAt"`
	PluginID       string              `json:"pluginId"`
	ConfigRevision uint64              `json:"configRevision"`
	Data           string              `json:"data"`
	Problem        *Problem            `json:"problem,omitempty"`
}

type PluginMutationResponse struct {
	Revision  uint64    `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
	PluginID  string    `json:"pluginId"`
	Problem   *Problem  `json:"problem,omitempty"`
}

type SettingsResponse struct {
	Revision     uint64               `json:"revision"`
	UpdatedAt    time.Time            `json:"updatedAt"`
	FileRevision uint64               `json:"fileRevision"`
	Settings     userconfig.Candidate `json:"settings"`
	Problem      *Problem             `json:"problem,omitempty"`
}

type SettingsValidationResponse struct {
	Revision  uint64               `json:"revision"`
	UpdatedAt time.Time            `json:"updatedAt"`
	Settings  userconfig.Candidate `json:"settings"`
	Problem   *Problem             `json:"problem,omitempty"`
}

type SettingsSaveResponse struct {
	Revision        uint64               `json:"revision"`
	UpdatedAt       time.Time            `json:"updatedAt"`
	FileRevision    uint64               `json:"fileRevision"`
	Settings        userconfig.Candidate `json:"settings"`
	RestartRequired bool                 `json:"restartRequired"`
	Problem         *Problem             `json:"problem,omitempty"`
}

type ProcessingResponse struct {
	Revision     uint64                `json:"revision"`
	UpdatedAt    time.Time             `json:"updatedAt"`
	FileRevision uint64                `json:"fileRevision"`
	Processing   userconfig.Processing `json:"processing"`
	Problem      *Problem              `json:"problem,omitempty"`
}

type ProcessingValidationResponse struct {
	Revision   uint64                `json:"revision"`
	UpdatedAt  time.Time             `json:"updatedAt"`
	Processing userconfig.Processing `json:"processing"`
	Problem    *Problem              `json:"problem,omitempty"`
}

type ProcessingSaveResponse struct {
	Revision     uint64                `json:"revision"`
	UpdatedAt    time.Time             `json:"updatedAt"`
	FileRevision uint64                `json:"fileRevision"`
	Processing   userconfig.Processing `json:"processing"`
	Persisted    bool                  `json:"persisted"`
	Applied      bool                  `json:"applied"`
	Problem      *Problem              `json:"problem,omitempty"`
}

type ProcessingPreviewResponse struct {
	Token   uint64   `json:"token"`
	Problem *Problem `json:"problem,omitempty"`
}

type ProcessingChannelSampleDTO struct {
	Channel      string  `json:"channel"`
	Input        float32 `json:"input"`
	InputValid   bool    `json:"inputValid"`
	Applied      float32 `json:"applied"`
	AppliedValid bool    `json:"appliedValid"`
	Draft        float32 `json:"draft"`
	DraftValid   bool    `json:"draftValid"`
}

type ProcessingSampleEvent struct {
	Token      uint64                       `json:"token"`
	Generation uint64                       `json:"generation"`
	Revision   uint64                       `json:"revision"`
	AtNS       int64                        `json:"atNs"`
	Warmup     bool                         `json:"warmup"`
	Channels   []ProcessingChannelSampleDTO `json:"channels"`
}

func pluginDTO(snapshot plugins.RuntimeSnapshot) PluginDTO {
	return PluginDTO{
		ConfigurablePort: snapshot.ConfigurablePort, SupportsRestricted: snapshot.SupportsRestricted, RestrictedAuthorized: snapshot.RestrictedAuthorized, LoopbackUDP: snapshot.LoopbackUDP,
		NativeToken:         snapshot.NativeToken,
		NativeAuthorized:    snapshot.NativeAuthorized,
		NativeUnavailable:   snapshot.NativeUnavailable,
		Repository:          snapshot.Repository,
		CrashPaused:         snapshot.CrashPaused,
		PauseFailed:         snapshot.PauseFailed,
		CleanupPending:      snapshot.CleanupPending,
		PluginSource:        snapshot.PluginSource,
		ID:                  snapshot.ID,
		Name:                snapshot.Name,
		Description:         snapshot.Description,
		Version:             snapshot.Version,
		Capabilities:        capabilityNames(snapshot.Capabilities),
		Enabled:             snapshot.Enabled,
		Active:              snapshot.Active,
		State:               string(snapshot.State),
		ConfigRevision:      snapshot.ConfigRevision,
		FrameRate:           finiteFrameRate(snapshot.FrameRate),
		ConsecutiveFailures: snapshot.ConsecutiveFailures,
		RestartCount:        snapshot.RestartCount,
		StartedAt:           optionalTime(snapshot.StartedAt),
		LastHeartbeatAt:     optionalTime(snapshot.LastHeartbeatAt),
		LastFrameAt:         optionalTime(snapshot.LastFrameAt),
		NextRestartAt:       optionalTime(snapshot.NextRestartAt),
		InstalledAt:         snapshot.InstalledAt.UTC(),
		LastEnabledAt:       optionalTime(snapshot.LastEnabledAt),
		LastError:           boundedMessage(snapshot.LastError),
		DeviceStatus:        pluginDeviceStatusDTO(snapshot.DeviceStatus),
		HasConfigForm:       snapshot.ConfigForm != nil,
		Troubleshooting:     pluginTroubleshootingDTO(snapshot.Troubleshooting),
	}
}

func pluginTroubleshootingDTO(guide plugins.Troubleshooting) *PluginTroubleshootingDTO {
	if len(guide.EnUS) == 0 && len(guide.ZhCN) == 0 {
		return nil
	}
	if guide.Validate() != nil {
		return nil
	}
	return &PluginTroubleshootingDTO{
		EnUS: append([]string(nil), guide.EnUS...),
		ZhCN: append([]string(nil), guide.ZhCN...),
	}
}

func pluginDeviceStatusDTO(status pluginapi.DeviceStatus) *PluginDeviceStatusDTO {
	if status.State == "" || status.Validate() != nil {
		return nil
	}
	return &PluginDeviceStatusDTO{State: string(status.State), Message: boundedMessage(status.Message)}
}

func validatePublicPluginID(pluginID string) error {
	if !validPublicText(pluginID, maxPublicPluginIDBytes) || !publicPluginIDPattern.MatchString(pluginID) {
		return &userconfig.ValidationError{Field: "pluginId", Err: errors.New("plugin ID is invalid")}
	}
	return nil
}

func validatePublicPluginSnapshot(snapshot plugins.RuntimeSnapshot) error {
	if err := validatePublicPluginID(snapshot.ID); err != nil {
		return &userconfig.ValidationError{Field: "plugins", Err: err}
	}
	for _, field := range []struct {
		name  string
		value string
		max   int
	}{
		{name: "name", value: snapshot.Name, max: maxPublicPluginNameBytes},
		{name: "description", value: snapshot.Description, max: maxPublicPluginDescriptionBytes},
		{name: "version", value: snapshot.Version, max: maxPublicPluginVersionBytes},
	} {
		if !validPublicText(field.value, field.max) {
			return &userconfig.ValidationError{Field: "plugins", Err: pluginDataValidation("plugin " + field.name + " violates public bounds")}
		}
	}
	if !validPublicPluginState(snapshot.State) {
		return &userconfig.ValidationError{Field: "plugins", Err: pluginDataValidation("plugin state violates public bounds")}
	}
	for _, value := range []time.Time{snapshot.StartedAt, snapshot.LastHeartbeatAt, snapshot.LastFrameAt, snapshot.NextRestartAt, snapshot.InstalledAt, snapshot.LastEnabledAt} {
		if value.IsZero() {
			continue
		}
		if _, err := value.MarshalJSON(); err != nil {
			return &userconfig.ValidationError{Field: "plugins", Err: pluginDataValidation("plugin timestamp cannot be encoded")}
		}
	}
	return nil
}

func validPublicPluginState(state plugins.State) bool {
	switch state {
	case "", plugins.StateDisabled, plugins.StateStopped, plugins.StateStarting,
		plugins.StateHandshaking, plugins.StateRunning, plugins.StateStopping,
		plugins.StateBackoff, plugins.StateCrashed, plugins.StateUnresponsive,
		plugins.StateIncompatible:
		return true
	default:
		return false
	}
}

func validPublicText(value string, maxBytes int) bool {
	return utf8.ValidString(value) && len(value) <= maxBytes
}

func capabilityNames(capabilities trackingmodel.Capability) []string {
	names := make([]string, 0, 3)
	if capabilities.Has(trackingmodel.CapabilityEye) {
		names = append(names, "eye")
	}
	if capabilities.Has(trackingmodel.CapabilityExpression) {
		names = append(names, "expression")
	}
	if capabilities.Has(trackingmodel.CapabilityLip) {
		names = append(names, "lip")
	}
	return names
}

func finiteFrameRate(frameRate float64) float64 {
	if math.IsNaN(frameRate) || math.IsInf(frameRate, 0) {
		return 0
	}
	return frameRate
}

func optionalTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	clone := value
	return &clone
}
