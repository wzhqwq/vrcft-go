package plugins

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
)

type Options struct {
	SafeMode         bool
	NativeGate       *pluginaccess.Gate
	HandshakeTimeout time.Duration
	HeartbeatTimeout time.Duration
	GracefulTimeout  time.Duration
	KillTimeout      time.Duration
	ControlCapacity  int
	EventCapacity    int
	Restart          RestartPolicy
}

func DefaultOptions() Options {
	// These are the host's v1 lifecycle and queue defaults. Applications with
	// different process or IPC budgets can override every value through Options.
	return Options{
		HandshakeTimeout: 5 * time.Second,
		HeartbeatTimeout: 5 * time.Second,
		GracefulTimeout:  2 * time.Second,
		KillTimeout:      2 * time.Second,
		ControlCapacity:  32,
		EventCapacity:    64,
		Restart:          DefaultRestartPolicy(),
	}
}

type managerDependencies struct {
	newSupervisor func(pluginSupervisorConfig) (pluginSupervisor, error)
	newSession    func(context.Context, uint64, sessionConfig, sessionDependencies) pluginSession
	now           func() time.Time
}

type managerLifecycle uint8

const (
	managerNotStarted managerLifecycle = iota
	managerStarting
	managerStarted
	managerClosing
	managerClosed
)

type pluginManager struct {
	updates     sync.WaitGroup
	permissions map[string]*nativePermission
	catalog     Catalog
	store       Store
	launcher    ProcessLauncher
	frameSink   FrameSink
	options     Options
	deps        managerDependencies
	events      *eventHub

	mu          sync.RWMutex
	lifecycle   managerLifecycle
	supervisors map[string]pluginSupervisor
	admissions  map[string]chan struct{}
	ids         []string
	settings    PluginSettings
	startDone   chan struct{}

	persistToken chan struct{}
	closeOnce    sync.Once
	closeDone    chan struct{}
	closeErr     error
	sessionID    atomic.Uint64
}

func NewManager(
	catalog Catalog,
	store Store,
	launcher ProcessLauncher,
	frameSink FrameSink,
	options Options,
) (Manager, error) {
	return newManager(catalog, store, launcher, frameSink, options, managerDependencies{})
}

func newManager(
	catalog Catalog,
	store Store,
	launcher ProcessLauncher,
	frameSink FrameSink,
	options Options,
	dependencies managerDependencies,
) (Manager, error) {
	if catalog == nil {
		return nil, errors.New("plugins: manager catalog is required")
	}
	if store == nil {
		return nil, errors.New("plugins: manager store is required")
	}
	if launcher == nil {
		return nil, errors.New("plugins: manager process launcher is required")
	}
	if frameSink == nil {
		return nil, errors.New("plugins: manager frame sink is required")
	}
	if err := validateManagerOptions(options); err != nil {
		return nil, err
	}
	if dependencies.newSupervisor == nil {
		dependencies.newSupervisor = newPluginSupervisor
	}
	if dependencies.newSession == nil {
		dependencies.newSession = newPluginSession
	}
	if dependencies.now == nil {
		dependencies.now = time.Now
	}
	startDone := make(chan struct{})
	close(startDone)
	manager := &pluginManager{
		catalog:      catalog,
		store:        store,
		launcher:     launcher,
		frameSink:    frameSink,
		options:      options,
		deps:         dependencies,
		events:       newEventHub(options.EventCapacity),
		supervisors:  make(map[string]pluginSupervisor),
		admissions:   make(map[string]chan struct{}),
		settings:     emptyPluginSettings(),
		startDone:    startDone,
		persistToken: make(chan struct{}, 1),
		closeDone:    make(chan struct{}),
	}
	manager.persistToken <- struct{}{}
	return manager, nil
}

func validateManagerOptions(options Options) error {
	if options.HandshakeTimeout <= 0 || options.HeartbeatTimeout <= 0 ||
		options.GracefulTimeout <= 0 || options.KillTimeout <= 0 ||
		options.ControlCapacity <= 0 || options.EventCapacity <= 0 {
		return errors.New("plugins: invalid manager options")
	}
	if err := validateRestartPolicy(options.Restart); err != nil {
		return errors.New("plugins: invalid manager options")
	}
	return nil
}

func (m *pluginManager) Start(ctx context.Context) error {
	if ctx == nil {
		return errors.New("plugins: manager context is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	switch m.lifecycle {
	case managerClosing, managerClosed:
		m.mu.Unlock()
		return ErrManagerClosed
	case managerNotStarted:
	default:
		m.mu.Unlock()
		return ErrInvalidState
	}
	m.lifecycle = managerStarting
	m.startDone = make(chan struct{})
	startDone := m.startDone
	m.mu.Unlock()

	plugins, err := m.catalog.Scan(ctx)
	if err != nil {
		m.finishFailedStart(startDone)
		return err
	}
	settings, err := m.store.Load(ctx)
	if err != nil {
		m.finishFailedStart(startDone)
		return err
	}
	settings = clonePluginSettings(settings)

	installed := make(map[string]InstalledPlugin, len(plugins))
	ids := make([]string, 0, len(plugins))
	for _, plugin := range plugins {
		id := plugin.Manifest.ID
		if plugin.Managed != nil && m.options.NativeGate == nil {
			m.finishFailedStart(startDone)
			return ErrInvalidState
		}
		if _, exists := installed[id]; exists {
			m.finishFailedStart(startDone)
			return fmt.Errorf("%w: %s", ErrDuplicatePluginID, id)
		}
		installed[id] = plugin
		ids = append(ids, id)
	}
	sort.Strings(ids)
	changed := false
	for _, id := range ids {
		preference := settings.Plugins[id]
		if preference.InstalledAt.IsZero() {
			preference.InstalledAt = m.deps.now().UTC()
			settings.Plugins[id] = preference
			changed = true
		}
	}
	if changed {
		if err := m.store.Save(ctx, settings); err != nil {
			m.finishFailedStart(startDone)
			return err
		}
	}

	permissions := make(map[string]*nativePermission)
	supervisors := make(map[string]pluginSupervisor, len(ids))
	admissions := make(map[string]chan struct{}, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			rollbackErr := closePluginSupervisors(supervisors)
			m.finishFailedStart(startDone)
			return errors.Join(err, rollbackErr)
		}
		plugin := installed[id]
		preference := settings.Plugins[id]
		preference.Config = preference.Config.Clone()
		if m.options.NativeGate != nil {
			permissions[id] = permissionForConfig(m.options.NativeGate, plugin, preference.InstalledAt, preference.Config.Data)
			preference.Enabled = preference.Enabled && permissions[id].authorized
		}
		if m.options.SafeMode {
			preference.Enabled = false
		}
		config := m.permissionSupervisorConfig(plugin, preference, permissions[id])
		supervisor, err := m.deps.newSupervisor(config)
		if err != nil {
			rollbackErr := closePluginSupervisors(supervisors)
			m.finishFailedStart(startDone)
			return errors.Join(err, rollbackErr)
		}
		supervisors[id] = supervisor
		admission := make(chan struct{}, 1)
		admission <- struct{}{}
		admissions[id] = admission
	}

	if err := ctx.Err(); err != nil {
		rollbackErr := closePluginSupervisors(supervisors)
		m.finishFailedStart(startDone)
		return errors.Join(err, rollbackErr)
	}
	m.mu.Lock()
	if m.lifecycle != managerStarting {
		m.mu.Unlock()
		rollbackErr := closePluginSupervisors(supervisors)
		close(startDone)
		if rollbackErr != nil {
			return errors.Join(ErrManagerClosed, rollbackErr)
		}
		return ErrManagerClosed
	}
	m.permissions = permissions
	m.supervisors = supervisors
	m.admissions = admissions
	m.ids = append([]string(nil), ids...)
	m.settings = settings
	m.lifecycle = managerStarted
	close(startDone)
	m.mu.Unlock()

	m.events.start()
	for _, id := range ids {
		snapshot := supervisors[id].Snapshot()
		m.events.Publish(Event{
			Type:     EventPluginDiscovered,
			PluginID: id,
			Snapshot: &snapshot,
		})
		m.publishSnapshot(id, snapshot)
	}
	return nil
}

func (m *pluginManager) finishFailedStart(startDone chan struct{}) {
	m.mu.Lock()
	if m.lifecycle == managerStarting {
		m.lifecycle = managerNotStarted
	}
	close(startDone)
	m.mu.Unlock()
}

func (m *pluginManager) supervisorConfig(
	plugin InstalledPlugin,
	preference PluginPreference,
) pluginSupervisorConfig {
	return m.permissionSupervisorConfig(plugin, preference, nil)
}

func (m *pluginManager) permissionSupervisorConfig(plugin InstalledPlugin, preference PluginPreference, permission *nativePermission) pluginSupervisorConfig {
	id := plugin.Manifest.ID
	// PublishLog is called only by this plugin's serialized supervisor loop.
	// That loop owns the instance and pending-loss state, preserving exact-next
	// delivery without a blocking mutex on the log path.
	var logInstanceID uint64
	var droppedLog uint64
	return pluginSupervisorConfig{
		Plugin:       plugin,
		Preference:   preference,
		Restart:      m.options.Restart,
		Subscription: pluginapi.Subscription{},
		NewSession: func(
			ctx context.Context,
			instanceID uint64,
			startup pluginapi.Startup,
			callbacks supervisorSessionCallbacks,
		) pluginSession {
			return m.deps.newSession(ctx, instanceID, sessionConfig{
				Plugin:           plugin,
				Startup:          startup,
				HandshakeTimeout: m.options.HandshakeTimeout,
				HeartbeatTimeout: m.options.HeartbeatTimeout,
				GracefulTimeout:  m.options.GracefulTimeout,
				KillTimeout:      m.options.KillTimeout,
				ControlCapacity:  m.options.ControlCapacity,
			}, sessionDependencies{
				permission:       permission,
				launcher:         m.launcher,
				frameSink:        m.frameSink,
				onProcessStarted: callbacks.ProcessStarted,
				onReady:          callbacks.Ready,
				onHeartbeat:      callbacks.Heartbeat,
				onFrame:          callbacks.Frame,
				onUnresponsive:   callbacks.Unresponsive,
				onStatus:         callbacks.Status,
				onLog:            callbacks.Log,
			})
		},
		OnRestartLimit: permission.pauseAfterCrashes,
		Publish: func(snapshot RuntimeSnapshot) {
			m.publishSnapshot(id, snapshot)
		},
		PublishStatus: func(status pluginapi.DeviceStatus) {
			snapshot, _ := m.Get(id)
			statusCopy := status
			m.publishIfStarted(Event{
				Type:     EventPluginStatus,
				PluginID: id,
				Snapshot: &snapshot,
				Status:   &statusCopy,
			})
		},
		PublishLog: func(log observedPluginLog) {
			if log.InstanceID != logInstanceID {
				logInstanceID = log.InstanceID
				droppedLog = 0
			}
			log.Dropped = saturatingAddUint64(log.Dropped, droppedLog)
			droppedLog = 0
			entry := log.Entry
			entry.PluginID = id
			if !m.publishIfStarted(Event{
				Type:     EventPluginLog,
				PluginID: id,
				Log:      &entry,
				Dropped:  log.Dropped,
			}) {
				droppedLog = saturatingAddUint64(log.Dropped, 1)
			}
		},
		NextSessionID:      m.nextSessionID,
		SupervisorCapacity: m.options.ControlCapacity,
	}
}

func (m *pluginManager) nextSessionID() uint64 {
	for {
		current := m.sessionID.Load()
		if current == math.MaxUint64 {
			return 0
		}
		if m.sessionID.CompareAndSwap(current, current+1) {
			return current + 1
		}
	}
}

func (m *pluginManager) publishSnapshot(id string, snapshot RuntimeSnapshot) {
	m.publishIfStarted(Event{
		Type:     EventPluginStateChanged,
		PluginID: id,
		Snapshot: &snapshot,
	})
}

func (m *pluginManager) publishIfStarted(event Event) bool {
	m.mu.RLock()
	_, exists := m.supervisors[event.PluginID]
	started := m.lifecycle == managerStarted && exists
	m.mu.RUnlock()
	if started {
		return m.events.Publish(event)
	}
	return false
}

func (m *pluginManager) List() []RuntimeSnapshot {
	m.mu.RLock()
	ids := append([]string(nil), m.ids...)
	supervisors := make([]pluginSupervisor, len(ids))
	preferences := make([]PluginPreference, len(ids))
	permissions := make([]*nativePermission, len(ids))
	for index, id := range ids {
		supervisors[index] = m.supervisors[id]
		permissions[index] = m.permissions[id]
		preferences[index] = m.settings.Plugins[id]
	}
	m.mu.RUnlock()
	snapshots := make([]RuntimeSnapshot, len(ids))
	for index, supervisor := range supervisors {
		snapshots[index] = permissions[index].overlay(overlayPreference(supervisor.Snapshot(), preferences[index]))
	}
	return snapshots
}

func (m *pluginManager) Get(id string) (RuntimeSnapshot, bool) {
	m.mu.RLock()
	supervisor, exists := m.supervisors[id]
	permission := m.permissions[id]
	preference := m.settings.Plugins[id]
	m.mu.RUnlock()
	if !exists {
		return RuntimeSnapshot{}, false
	}
	return permission.overlay(overlayPreference(supervisor.Snapshot(), preference)), true
}

func (m *pluginManager) PluginConfig(id string) (pluginapi.Config, bool) {
	m.mu.RLock()
	preference, ok := m.settings.Plugins[id]
	_, installed := m.supervisors[id]
	m.mu.RUnlock()
	if !ok || !installed {
		return pluginapi.Config{}, false
	}
	return preference.Config.Clone(), true
}

func overlayPreference(snapshot RuntimeSnapshot, preference PluginPreference) RuntimeSnapshot {
	snapshot.Enabled = preference.Enabled
	snapshot.ConfigRevision = preference.Config.Revision
	snapshot.InstalledAt = preference.InstalledAt
	snapshot.LastEnabledAt = preference.LastEnabledAt
	return snapshot.clone()
}

func (m *pluginManager) Enable(ctx context.Context, id string) error {
	if m.options.SafeMode {
		return ErrInvalidState
	}
	return m.updateEnabled(ctx, id, true, supervisorEnable)
}

func (m *pluginManager) Disable(ctx context.Context, id string) error {
	return m.updateEnabled(ctx, id, false, supervisorDisable)
}

func (m *pluginManager) updateEnabled(
	ctx context.Context,
	id string,
	enabled bool,
	kind supervisorCommandKind,
) error {
	return m.persistAndCommand(ctx, id, func(settings *PluginSettings) (bool, error) {
		preference := settings.Plugins[id]
		if enabled && m.options.NativeGate != nil {
			// An uninstall may have retired this installation while Enable
			// waited for admission.
			s, ok := m.Get(id)
			if !ok || (!s.NativeAuthorized && !s.RestrictedAuthorized) {
				return false, pluginaccess.ErrNotAuthorized
			}
		}
		if preference.Enabled == enabled {
			return false, nil
		}
		preference.Enabled = enabled
		if enabled {
			preference.LastEnabledAt = m.deps.now().UTC()
		}
		preference.Config = preference.Config.Clone()
		settings.Plugins[id] = preference
		return true, nil
	}, supervisorCommand{kind: kind})
}

func (m *pluginManager) UpdateConfig(
	ctx context.Context,
	id string,
	config pluginapi.Config,
) error {
	config = config.Clone()
	return m.persistAndCommand(ctx, id, func(settings *PluginSettings) (bool, error) {
		preference := settings.Plugins[id]
		m.mu.RLock()
		supervisor := m.supervisors[id]
		m.mu.RUnlock()
		if !supervisor.Snapshot().ConfigForm.Accepts(config.Data) {
			return false, ErrInvalidState
		}
		state := controlState{Config: preference.Config.Clone()}
		changed, err := state.applyConfig(config)
		if err != nil || !changed {
			return changed, err
		}
		preference.Config = state.Config.Clone()
		settings.Plugins[id] = preference
		return true, nil
	}, supervisorCommand{kind: supervisorConfig, config: config})
}

func (m *pluginManager) persistAndCommand(
	ctx context.Context,
	id string,
	update func(*PluginSettings) (bool, error),
	command supervisorCommand,
) error {
	if ctx == nil {
		return errors.New("plugins: manager context is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := m.controlTarget(id)
	if err != nil {
		return err
	}
	admissionToken := target.admission
	if err := acquireManagerToken(ctx, admissionToken); err != nil {
		return err
	}
	admissionHeld := true
	releaseAdmission := func() {
		if admissionHeld {
			admissionToken <- struct{}{}
			admissionHeld = false
		}
	}
	defer releaseAdmission()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.persistToken:
	}
	tokenHeld := true
	releaseToken := func() {
		if tokenHeld {
			m.persistToken <- struct{}{}
			tokenHeld = false
		}
	}
	defer releaseToken()

	currentTarget, err := m.controlTarget(id)
	if err != nil {
		return err
	}
	if currentTarget.admission != admissionToken {
		return ErrUnknownPlugin
	}
	supervisor := currentTarget.supervisor
	m.mu.RLock()
	next := clonePluginSettings(m.settings)
	m.mu.RUnlock()
	changed, err := update(&next)
	if err != nil {
		return err
	}
	if changed {
		m.mu.RLock()
		permission := m.permissions[id]
		m.mu.RUnlock()
		var port uint16
		var restricted bool
		if command.kind == supervisorConfig && permission != nil {
			port, restricted = permission.plugin.restrictedPort(next.Plugins[id].Config.Data)
			permission.mu.Lock()
			denied := permission.authorized && permission.request.Mode == pluginaccess.Restricted && (!restricted || port != permission.request.LoopbackUDP)
			permission.mu.Unlock()
			if denied {
				return pluginaccess.ErrNotAuthorized
			}
		}
		if err := m.store.Save(ctx, next); err != nil {
			return err
		}
		if command.kind == supervisorConfig && permission != nil {
			permission.updatePort(port, restricted)
		}
		m.mu.Lock()
		m.settings = clonePluginSettings(next)
		m.mu.Unlock()
	}
	// The whole-settings Save must be serialized, but a plugin's runtime
	// delivery must not hold that serialization and stall other plugins.
	releaseToken()
	result, admission := beginSupervisorCommand(
		context.WithoutCancel(ctx),
		supervisor,
		command,
	)
	admissionErr := admission.wait()
	releaseAdmission()
	return finishManagerCommand(ctx, result, admissionErr)
}

func (m *pluginManager) Restart(ctx context.Context, id string) error {
	if m.options.SafeMode {
		return ErrInvalidState
	}
	return m.command(ctx, id, supervisorCommand{kind: supervisorRestart})
}

func (m *pluginManager) SetActive(ctx context.Context, id string, active bool) error {
	return m.command(ctx, id, supervisorCommand{
		kind:        supervisorActive,
		active:      active,
		forceActive: !active,
	})
}

func (m *pluginManager) UpdateSubscription(
	ctx context.Context,
	id string,
	subscription pluginapi.Subscription,
) error {
	return m.command(ctx, id, supervisorCommand{
		kind:         supervisorSubscription,
		subscription: subscription,
	})
}

func (m *pluginManager) command(ctx context.Context, id string, command supervisorCommand) error {
	if ctx == nil {
		return errors.New("plugins: manager context is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := m.controlTarget(id)
	if err != nil {
		return err
	}
	if err := acquireManagerToken(ctx, target.admission); err != nil {
		return err
	}
	// A live update may have replaced the supervisor while we waited.
	current, err := m.controlTarget(id)
	if err != nil || current.admission != target.admission {
		target.admission <- struct{}{}
		if err != nil {
			return err
		}
		return ErrUnknownPlugin
	}
	result, admission := beginSupervisorCommand(ctx, current.supervisor, command)
	admissionErr := admission.wait()
	target.admission <- struct{}{}
	return finishManagerCommand(ctx, result, admissionErr)
}

type managerControlTarget struct {
	supervisor pluginSupervisor
	admission  chan struct{}
}

func (m *pluginManager) controlTarget(id string) (managerControlTarget, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	switch m.lifecycle {
	case managerClosing, managerClosed:
		return managerControlTarget{}, ErrManagerClosed
	case managerStarted:
	default:
		return managerControlTarget{}, ErrManagerNotStarted
	}
	supervisor, exists := m.supervisors[id]
	if !exists {
		return managerControlTarget{}, ErrUnknownPlugin
	}
	return managerControlTarget{
		supervisor: supervisor,
		admission:  m.admissions[id],
	}, nil
}

func acquireManagerToken(ctx context.Context, token chan struct{}) error {
	select {
	case <-token:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func beginSupervisorCommand(
	ctx context.Context,
	supervisor pluginSupervisor,
	command supervisorCommand,
) (<-chan error, *supervisorAdmission) {
	admission := newSupervisorAdmission()
	command.admission = admission
	result := make(chan error, 1)
	go func() {
		err := supervisor.Command(ctx, command)
		admission.signal(err)
		result <- err
	}()
	return result, admission
}

func finishManagerCommand(
	ctx context.Context,
	result <-chan error,
	admissionErr error,
) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if admissionErr != nil {
		return admissionErr
	}
	select {
	case err := <-result:
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *pluginManager) Subscribe(ctx context.Context) <-chan Event {
	return m.events.Subscribe(ctx)
}

func (m *pluginManager) Close(ctx context.Context) error {
	if ctx == nil {
		return errors.New("plugins: manager context is required")
	}
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.lifecycle = managerClosing
		startDone := m.startDone
		m.mu.Unlock()
		go m.finishClose(startDone)
	})
	select {
	case <-m.closeDone:
		m.mu.RLock()
		err := m.closeErr
		m.mu.RUnlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *pluginManager) finishClose(startDone <-chan struct{}) {
	<-startDone
	m.updates.Wait()
	m.mu.RLock()
	supervisors := make(map[string]pluginSupervisor, len(m.supervisors))
	for id, supervisor := range m.supervisors {
		supervisors[id] = supervisor
	}
	m.mu.RUnlock()
	err := closePluginSupervisors(supervisors)
	m.events.Close()
	m.mu.Lock()
	m.closeErr = err
	m.lifecycle = managerClosed
	close(m.closeDone)
	m.mu.Unlock()
}

func closePluginSupervisors(supervisors map[string]pluginSupervisor) error {
	results := make(chan error, len(supervisors))
	for _, supervisor := range supervisors {
		go func(supervisor pluginSupervisor) {
			results <- supervisor.Close(context.Background())
		}(supervisor)
	}
	var result error
	for range supervisors {
		result = errors.Join(result, <-results)
	}
	return result
}
