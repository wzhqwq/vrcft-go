package plugins

import (
	"context"
	"crypto/rand"
	"errors"
)

var (
	ErrMissingFile    = errors.New("plugin file missing")
	ErrUnexpectedFile = errors.New("unexpected plugin file")
	ErrChecksum       = errors.New("plugin checksum mismatch")
	ErrRediscover     = errors.New("plugin needs rediscovery")
)

// CheckIntegrity verifies a single displayed installation. Never launch code
// or silently approve new bytes. Keep the desired enabled state on failure.
func (m *pluginManager) CheckIntegrity(ctx context.Context, id, token string) string {
	target, err := m.controlTarget(id)
	if err != nil || token == "" || acquireManagerToken(ctx, target.admission) != nil {
		return "stale"
	}
	defer func() { target.admission <- struct{}{} }()
	m.mu.RLock()
	p := m.permissions[id]
	valid := m.lifecycle == managerStarted && m.supervisors[id] == target.supervisor
	m.mu.RUnlock()
	if !valid || p == nil {
		return "stale"
	}
	result, stop := p.verifyNow(token)
	if stop {
		if err := target.supervisor.Command(context.Background(), supervisorCommand{kind: supervisorDisable}); err != nil {
			return "failed"
		}
	}
	return result
}

func (r *nativePermission) verifyNow(token string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cleanupPending || r.token != token {
		return "stale", false
	}
	before, authorized := r.request, r.authorized
	valid := r.refresh()
	if valid && r.request == before {
		if authorized && r.gate.Check(before) != nil {
			r.authorized = false
			r.token = rand.Text()
			return "grant_changed", true
		}
		if authorized || r.plugin.Managed != nil {
			return "verified", false
		}
		return "unchanged", false
	}
	if authorized {
		// Revoke the original grant even if refresh lost the installation ID.
		if err := r.gate.Revoke(before.PluginID); err != nil {
			return "failed", true
		}
	}
	if !valid {
		switch {
		case errors.Is(r.verifyErr, ErrMissingFile):
			return "missing", authorized
		case errors.Is(r.verifyErr, ErrUnexpectedFile):
			return "unexpected", authorized
		case errors.Is(r.verifyErr, ErrChecksum):
			return "checksum", authorized
		case errors.Is(r.verifyErr, ErrRediscover):
			return "rediscover", authorized
		}
		return "unavailable", authorized
	}
	return "changed", authorized
}
