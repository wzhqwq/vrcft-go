package application

import (
	"context"
	"errors"

	"github.com/wzhqwq/vrcft-go/internal/pluginaccess"
	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

func (a *Application) CheckIntegrity(ctx context.Context, id, token string) string {
	if a.requireRunning(ctx) != nil {
		return "stale"
	}
	owner, ok := a.plugins.(interface {
		CheckIntegrity(context.Context, string, string) string
	})
	if !ok {
		return "failed"
	}
	result := owner.CheckIntegrity(ctx, id, token)
	switch result {
	case "changed", "grant_changed", "unavailable", "failed", "missing", "unexpected", "checksum", "rediscover":
		a.tracking.RemoveSource(id)
	}
	return result
}

func (a *Application) InstallPackage(ctx context.Context, id, path, digest string, reuse bool) error {
	if err := a.requireRunning(ctx); err != nil {
		return err
	}
	owner, ok := a.plugins.(plugins.PackageManager)
	if !ok {
		return ErrInvalidLifecycle
	}
	return owner.InstallPackage(ctx, id, path, digest, reuse)
}

// UpdatePackage reports whether the receipt changed independently of any
// subsequent consumer synchronization error.
func (a *Application) UpdatePackage(ctx context.Context, id, token, path, digest string, mode pluginaccess.Mode) (bool, error) {
	if err := a.requireRunning(ctx); err != nil {
		return false, err
	}
	owner, ok := a.plugins.(plugins.PackageManager)
	if !ok {
		return false, ErrInvalidLifecycle
	}
	if err := owner.UpdatePackage(ctx, id, token, path, digest, mode); err != nil {
		return false, err
	}
	return true, a.syncEnabledPlugin(ctx, id)
}

func (a *Application) UninstallPackage(ctx context.Context, id, token string) error {
	if err := a.requireRunning(ctx); err != nil {
		return err
	}
	owner, ok := a.plugins.(plugins.PackageManager)
	if !ok {
		return ErrInvalidLifecycle
	}
	err := owner.UninstallPackage(ctx, id, token)
	if err == nil || errors.Is(err, plugins.ErrCleanupPending) {
		a.tracking.RemoveSource(id)
	}
	return err
}

func (a *Application) SetRestrictedAccess(ctx context.Context, id, token string) error {
	if err := a.requireRunning(ctx); err != nil {
		return err
	}
	owner, ok := a.plugins.(plugins.PackageManager)
	if !ok {
		return ErrInvalidLifecycle
	}
	if err := owner.SetRestrictedAccess(ctx, id, token); err != nil {
		return err
	}
	return a.syncEnabledPlugin(ctx, id)
}

func (a *Application) syncEnabledPlugin(ctx context.Context, id string) error {
	runner, ok := a.coordinator.(*coordinatorRunner)
	if !ok || runner.coordinator == nil {
		return nil
	}
	_, err := runner.coordinator.sendConsumerCommand(ctx, consumerCommand{enabledPlugin: id})
	return err
}
