package plugins

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
)

// PendingUpdate leaves the active receipt unchanged until Commit succeeds.
type PendingUpdate struct {
	Plugin  InstalledPlugin
	Commit  func(PluginPreference) error
	Discard func()
}

var ErrUpdateTrial = errors.New("plugins: replacement failed verification or handshake")

type reviewedPortKey struct{}

// WithReviewedPort binds trial authorization to the endpoint displayed by the host.
func WithReviewedPort(ctx context.Context, port uint16) context.Context {
	return context.WithValue(ctx, reviewedPortKey{}, port)
}

func (m *pluginManager) UpdatePackage(ctx context.Context, id, token, path, digest string, mode pluginaccess.Mode) (err error) {
	if m.options.SafeMode {
		return ErrInvalidState
	}
	if mode != pluginaccess.Native && mode != pluginaccess.Restricted {
		return ErrInvalidState
	}
	target, err := m.controlTarget(id)
	if err != nil {
		return err
	}
	if err = acquireManagerToken(ctx, target.admission); err != nil {
		return err
	}
	defer func() { target.admission <- struct{}{} }()
	m.mu.Lock()
	old := m.permissions[id]
	if m.lifecycle != managerStarted || m.supervisors[id] != target.supervisor || old == nil || old.plugin.Managed == nil || old.plugin.Managed.Prepare == nil {
		m.mu.Unlock()
		return ErrInvalidState
	}
	m.updates.Add(1)
	defer m.updates.Done()
	pref := m.settings.Plugins[id]
	pref.Config = pref.Config.Clone()
	m.mu.Unlock()
	if token == "" || old.overlay(RuntimeSnapshot{}).NativeToken != token {
		return ErrInvalidState
	}
	pending, err := old.plugin.Managed.Prepare(path, digest, repositoryFrom(ctx))
	if err != nil {
		return err
	}
	defer pending.Discard()
	p := pending.Plugin
	if p.Manifest.ID != id || p.Managed == nil || p.Managed.Gate == nil || p.Managed.Gate == old.gate {
		return ErrInvalidState
	}
	if !p.Manifest.ConfigForm.Accepts(pref.Config.Data) {
		return ErrInvalidState
	}
	permission := permissionForConfig(p.Managed.Gate, p, pref.InstalledAt, pref.Config.Data)
	if mode == pluginaccess.Restricted {
		port, ok := ctx.Value(reviewedPortKey{}).(uint16)
		if !ok {
			port = p.Managed.UDPPort
		}
		if !permission.restricted || port != permission.port {
			return pluginaccess.ErrNotAuthorized
		}
	}
	if err = permission.change(permission.token, true, mode); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if old.overlay(RuntimeSnapshot{}).NativeToken != token {
		return ErrInvalidState
	}

	// Pause this supervisor only. The persistent desired state stays unchanged.
	previous := target.supervisor
	defer func() {
		m.mu.RLock()
		running := m.lifecycle == managerStarted
		m.mu.RUnlock()
		if err != nil && pref.Enabled && running {
			old.mu.Lock()
			resume := old.authorized && old.refresh() && old.gate.Check(old.request) == nil
			old.mu.Unlock()
			if resume {
				err = errors.Join(err, previous.Command(context.Background(), supervisorCommand{kind: supervisorEnable}))
			}
		}
	}()
	if err = previous.Command(context.Background(), supervisorCommand{kind: supervisorDisable}); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}

	trialPref := pref
	trialPref.Enabled = true
	trialPref.Config = pref.Config.Clone()
	config := m.permissionSupervisorConfig(p, trialPref, permission)
	var live atomic.Bool
	ready := make(chan bool, 1)
	publish, status, log := config.Publish, config.PublishStatus, config.PublishLog
	config.Publish = func(s RuntimeSnapshot) {
		if live.Load() {
			publish(s)
			return
		}
		switch s.State {
		case StateStopped:
			if s.SessionID == 0 {
				return
			}
			fallthrough
		case StateRunning, StateCrashed, StateIncompatible, StateBackoff, StateUnresponsive:
			select {
			case ready <- s.State == StateRunning:
			default:
			}
		}
	}
	config.PublishStatus = func(s pluginapi.DeviceStatus) {
		if live.Load() {
			status(s)
		}
	}
	config.PublishLog = func(l observedPluginLog) {
		if live.Load() {
			log(l)
		}
	}
	candidate, err := m.deps.newSupervisor(config)
	if err != nil {
		return err
	}
	defer func() {
		if !live.Load() {
			_ = candidate.Close(context.Background())
		}
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case success := <-ready:
		if !success || candidate.Snapshot().State != StateRunning {
			return ErrUpdateTrial
		}
	}
	if !pref.Enabled {
		if err = candidate.Command(ctx, supervisorCommand{kind: supervisorDisable}); err != nil {
			return err
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	m.mu.RLock()
	running := m.lifecycle == managerStarted
	m.mu.RUnlock()
	if !running {
		return ErrManagerClosed
	}
	// A concurrent revocation invalidates the review even after handshake.
	// Retire the previous review token before releasing its permission lock.
	old.mu.Lock()
	if old.token != token {
		old.mu.Unlock()
		return ErrInvalidState
	}
	err = pending.Commit(pref)
	if err == nil {
		old.token = ""
	}
	old.mu.Unlock()
	if err != nil {
		return err
	}
	_ = previous.Close(context.Background())
	m.mu.Lock()
	m.permissions[id] = permission
	m.supervisors[id] = candidate
	live.Store(true)
	m.mu.Unlock()
	m.publishSnapshot(id, candidate.Snapshot())
	return nil
}
