package plugins

import (
	"context"
	"errors"
	"slices"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
)

type repositoryKey struct{}

// WithRepository carries the host-selected index URL as provenance only.
// It has no effect on installation identity or authorization.
func WithRepository(ctx context.Context, index string) context.Context {
	return context.WithValue(ctx, repositoryKey{}, index)
}
func repositoryFrom(ctx context.Context) string {
	index, _ := ctx.Value(repositoryKey{}).(string)
	return index
}

var ErrCleanupPending = errors.New("plugins: uninstall cleanup pending")

// ManagedPackage binds installation-specific operations to host-owned receipts.
// Directory plugins have no removal callback.
type ManagedPackage struct {
	CleanupPending bool
	Digest         string
	Gate           *pluginaccess.Gate
	Publisher      string
	Repository     string
	Prepare        func(path, digest, repository string) (*PendingUpdate, error)
	Restricted     bool
	UDPPort        uint16
	Stage          func(string) error
	Verify         func() (pluginaccess.Request, error)
	Remove         func() error
}

type PackageManager interface {
	CheckIntegrity(ctx context.Context, id, token string) string
	UpdatePackage(ctx context.Context, id, token, path, digest string, mode pluginaccess.Mode) error
	Manager
	SetNativeAccess(context.Context, string, string, bool) error
	SetRestrictedAccess(context.Context, string, string) error
	InstallPackage(ctx context.Context, id, path, digest string, reuse bool) error
	UninstallPackage(ctx context.Context, id, token string) error
}

func (m *pluginManager) InstallPackage(ctx context.Context, id, path, digest string, reuse bool) (err error) {
	catalog, ok := m.catalog.(interface {
		Install(string, string, string, string) (InstalledPlugin, error)
	})
	if !ok || m.options.NativeGate == nil {
		return ErrInvalidState
	}
	if _, exists := m.Get(id); exists {
		return ErrDuplicatePluginID
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	p, err := catalog.Install(id, path, digest, repositoryFrom(ctx))
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, p.Managed.Remove())
		}
	}()
	permission := newNativePermission(m.options.NativeGate, p, m.deps.now())
	if permission.overlay(RuntimeSnapshot{}).NativeUnavailable {
		return ErrInvalidManifest
	}
	if err = acquireManagerToken(ctx, m.persistToken); err != nil {
		return err
	}
	defer func() { m.persistToken <- struct{}{} }()
	m.mu.RLock()
	next := clonePluginSettings(m.settings)
	_, exists := m.supervisors[id]
	running := m.lifecycle == managerStarted
	m.mu.RUnlock()
	if !running || exists {
		return ErrInvalidState
	}
	pref := PluginPreference{InstalledAt: m.deps.now().UTC()}
	if reuse {
		pref.Config = next.Plugins[id].Config.Clone()
	}
	if !p.Manifest.ConfigForm.Accepts(pref.Config.Data) {
		return ErrInvalidState
	}
	permission.updatePort(p.restrictedPort(pref.Config.Data))
	next.Plugins[id] = pref
	supervisor, err := m.deps.newSupervisor(m.permissionSupervisorConfig(p, pref, permission))
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = supervisor.Close(context.Background())
		}
	}()
	if err = m.store.Save(ctx, next); err != nil {
		return err
	}
	m.mu.Lock()
	if m.lifecycle != managerStarted {
		m.mu.Unlock()
		return ErrManagerClosed
	}
	m.settings = next
	m.supervisors[id] = supervisor
	m.permissions[id] = permission
	m.admissions[id] = make(chan struct{}, 1)
	m.admissions[id] <- struct{}{}
	m.ids = append(m.ids, id)
	slices.Sort(m.ids)
	m.mu.Unlock()
	s, _ := m.Get(id)
	m.events.Publish(Event{Type: EventPluginDiscovered, PluginID: id, Snapshot: &s})
	return nil
}

func (m *pluginManager) UninstallPackage(ctx context.Context, id, token string) error {
	m.mu.RLock()
	permission := m.permissions[id]
	m.mu.RUnlock()
	if permission == nil || permission.plugin.Managed == nil || token == "" || permission.overlay(RuntimeSnapshot{}).NativeToken != token {
		return ErrInvalidState
	}
	if err := m.Disable(ctx, id); err != nil {
		return err
	}
	target, err := m.controlTarget(id)
	if err != nil {
		return err
	}
	if err = acquireManagerToken(ctx, target.admission); err != nil {
		return err
	}
	defer func() { target.admission <- struct{}{} }()
	m.mu.RLock()
	same := m.permissions[id] == permission && !m.settings.Plugins[id].Enabled
	m.mu.RUnlock()
	if !same || permission.overlay(RuntimeSnapshot{}).NativeToken != token {
		return ErrInvalidState
	}
	// Disable has joined the session. Keep admission closed until removal is
	// visible so no enable or automatic retry can race cleanup.
	permission.mu.Lock()
	err = permission.plugin.Managed.Remove()
	if errors.Is(err, ErrCleanupPending) {
		permission.cleanupPending = true
		permission.authorized = false
	}
	permission.mu.Unlock()
	if err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.permissions, id)
	delete(m.admissions, id)
	delete(m.supervisors, id)
	m.ids = slices.DeleteFunc(m.ids, func(candidate string) bool { return candidate == id })
	m.mu.Unlock()
	err = target.supervisor.Close(context.Background())
	m.events.Publish(Event{Type: EventPluginRemoved, PluginID: id})
	return err
}
