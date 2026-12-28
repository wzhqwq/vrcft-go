package plugins

import (
	"time"

	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

type State string

const (
	StateDisabled     State = "disabled"
	StateStopped      State = "stopped"
	StateStarting     State = "starting"
	StateHandshaking  State = "handshaking"
	StateRunning      State = "running"
	StateStopping     State = "stopping"
	StateBackoff      State = "backoff"
	StateCrashed      State = "crashed"
	StateUnresponsive State = "unresponsive"
	StateIncompatible State = "incompatible"
)

type RuntimeSnapshot struct {
	CrashPaused          bool
	PauseFailed          bool
	CleanupPending       bool
	PackageDigest        string
	PackagePublisher     string
	Repository           string
	ConfigurablePort     bool
	SupportsRestricted   bool
	RestrictedAuthorized bool
	LoopbackUDP          uint16
	NativeToken          string
	NativeAuthorized     bool
	NativeUnavailable    bool
	PluginSource         string
	ID                   string
	Name                 string
	Description          string
	Version              string
	Capabilities         trackingmodel.Capability

	Enabled bool
	Active  bool
	State   State
	PID     int
	// SessionID is positive and manager-wide for a launched session. It stays
	// on loss snapshots and changes before a replacement session is published.
	SessionID uint64

	ConfigRevision         uint64
	SubscriptionGeneration uint64

	StartedAt       time.Time
	LastHeartbeatAt time.Time
	LastFrameAt     time.Time
	InstalledAt     time.Time
	LastEnabledAt   time.Time
	NextRestartAt   time.Time

	FrameRate float64

	ConsecutiveFailures int
	RestartCount        int
	LastError           string
	DeviceStatus        pluginapi.DeviceStatus
	ConfigForm          *ConfigForm
	Troubleshooting     Troubleshooting
}

func (s RuntimeSnapshot) clone() RuntimeSnapshot {
	s.ConfigForm = s.ConfigForm.Clone()
	s.Troubleshooting = s.Troubleshooting.clone()
	return s
}
