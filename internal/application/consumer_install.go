package application

import (
	"context"
	"fmt"
	"math"

	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

// reconcileConsumers applies the union of OSC and UI requirements. It never
// changes the OSC catalog, which remains owned by Avatar-plan installation.
func (installer *planInstaller) reconcileConsumers(ctx context.Context, plan planView, consumers *consumerRegistry) error {
	if ctx == nil {
		return fmt.Errorf("reconcile consumers: context is required")
	}
	if installer.trackingGeneration == math.MaxUint64 {
		return fmt.Errorf("reconcile consumers: tracking generation exhausted")
	}
	plugins := installer.sortedPlugins()
	generation := installer.trackingGeneration + 1
	if plan != nil && plan.Generation() > generation {
		generation = plan.Generation()
	}
	if err := installer.tracking.SetGeneration(generation); err != nil {
		return fmt.Errorf("set tracking generation %d: %w", generation, err)
	}
	installer.trackingGeneration = generation
	for _, plugin := range plugins {
		subscription := currentSubscription(plan, consumers, generation, plugin.Capabilities)
		if !plugin.Enabled || subscription.Capabilities == 0 {
			if err := installer.control(ctx, func(controlCtx context.Context) error {
				return installer.plugins.SetActive(controlCtx, plugin.ID, false)
			}); err != nil {
				return fmt.Errorf("deactivate plugin %s: %w", plugin.ID, err)
			}
			continue
		}
		if err := installer.control(ctx, func(controlCtx context.Context) error {
			return installer.plugins.UpdateSubscription(controlCtx, plugin.ID, subscription)
		}); err != nil {
			return fmt.Errorf("subscribe plugin %s: %w", plugin.ID, err)
		}
		if !plugin.Active {
			if err := installer.control(ctx, func(controlCtx context.Context) error {
				return installer.plugins.SetActive(controlCtx, plugin.ID, true)
			}); err != nil {
				return fmt.Errorf("activate plugin %s: %w", plugin.ID, err)
			}
		}
	}
	return nil
}

// Newly enabled plugins join the existing tracking generation. Other sessions
// keep their current subscriptions and continue delivering frames.
func (installer *planInstaller) syncEnabledPlugin(ctx context.Context, plan planView, consumers *consumerRegistry, id string) error {
	generation := installer.trackingGeneration
	if generation == 0 {
		return nil
	}
	for _, p := range installer.sortedPlugins() {
		if p.ID != id || !p.Enabled {
			continue
		}
		sub := currentSubscription(plan, consumers, generation, p.Capabilities)
		if sub.Capabilities != 0 {
			if err := installer.control(ctx, func(c context.Context) error { return installer.plugins.UpdateSubscription(c, id, sub) }); err != nil {
				return err
			}
		}
		return installer.control(ctx, func(c context.Context) error { return installer.plugins.SetActive(c, id, sub.Capabilities != 0) })
	}
	return nil
}

func currentSubscription(plan planView, consumers *consumerRegistry, generation uint64, caps trackingmodel.Capability) pluginapi.Subscription {
	var sub pluginapi.Subscription
	if usablePlan(plan) {
		if required, ok := plan.SubscriptionFor(caps); ok {
			sub = required
			sub.Generation = generation
		}
	}
	if consumers != nil {
		sub = unionPluginSubscription(sub, consumers.subscription(generation, caps))
	}
	return sub
}

func unionPluginSubscription(left, right pluginapi.Subscription) pluginapi.Subscription {
	if left.Capabilities == 0 {
		return right
	}
	if right.Capabilities == 0 {
		return left
	}
	union := left
	union.Capabilities |= right.Capabilities
	if left.Capabilities.Has(trackingmodel.CapabilityEye) && right.Capabilities.Has(trackingmodel.CapabilityEye) {
		if left.Eye == 0 || right.Eye == 0 {
			union.Eye = 0
		} else {
			union.Eye |= right.Eye
		}
	} else if right.Capabilities.Has(trackingmodel.CapabilityEye) {
		union.Eye = right.Eye
	}
	if left.Capabilities.Has(trackingmodel.CapabilityExpression) && right.Capabilities.Has(trackingmodel.CapabilityExpression) {
		if left.Expressions.IsZero() || right.Expressions.IsZero() {
			union.Expressions = trackingmodel.ExpressionMask{}
		} else {
			for index := range union.Expressions.Words {
				union.Expressions.Words[index] |= right.Expressions.Words[index]
			}
		}
	} else if right.Capabilities.Has(trackingmodel.CapabilityExpression) {
		union.Expressions = right.Expressions
	}
	return union.Normalize()
}
