package application

import (
	"context"

	"github.com/wzhqwq/vrcft-go/internal/plugins"
)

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

func (a *Application) UninstallPackage(ctx context.Context, id, token string) error {
	if err := a.requireRunning(ctx); err != nil {
		return err
	}
	owner, ok := a.plugins.(plugins.PackageManager)
	if !ok {
		return ErrInvalidLifecycle
	}
	if err := owner.UninstallPackage(ctx, id, token); err != nil {
		return err
	}
	a.tracking.RemoveSource(id)
	return nil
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
