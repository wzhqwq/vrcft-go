package application

import (
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

func TestConsumerRegistryUnionsExactChannelRequirements(t *testing.T) {
	registry := newConsumerRegistry()
	left := registry.add(ConsumerDescription{Channels: []processing.ChannelID{
		processing.ChannelEyeLeftGazeX, processing.ChannelEyeLeftGazeY,
	}})
	expression, ok := processing.ExpressionChannel(trackingmodel.ExpressionJawOpen)
	if !ok {
		t.Fatal("JawOpen is not a processing channel")
	}
	right := registry.add(ConsumerDescription{Channels: []processing.ChannelID{expression, expression}, LipActivity: true})

	subscription := registry.subscription(7, trackingmodel.CapabilityEye|trackingmodel.CapabilityExpression|trackingmodel.CapabilityLip)
	if subscription.Generation != 7 || subscription.Capabilities != trackingmodel.CapabilityEye|trackingmodel.CapabilityExpression|trackingmodel.CapabilityLip {
		t.Fatalf("subscription header = %+v", subscription)
	}
	if subscription.Eye != trackingmodel.EyeValidLeftGaze || !subscription.Expressions.Has(trackingmodel.ExpressionJawOpen) {
		t.Fatalf("subscription detail = %+v", subscription)
	}

	registry.remove(left)
	subscription = registry.subscription(8, trackingmodel.CapabilityEye|trackingmodel.CapabilityExpression|trackingmodel.CapabilityLip)
	if subscription.Capabilities.Has(trackingmodel.CapabilityEye) || subscription.Eye != 0 {
		t.Fatalf("removed eye consumer still subscribed: %+v", subscription)
	}
	registry.remove(right)
	if !registry.empty() || registry.subscription(9, trackingmodel.CapabilityEye|trackingmodel.CapabilityExpression|trackingmodel.CapabilityLip).Capabilities != 0 {
		t.Fatal("last consumer removal retained subscription")
	}
}

func TestConsumerRegistryRejectsUnknownChannel(t *testing.T) {
	registry := newConsumerRegistry()
	if _, err := registry.register(ConsumerDescription{Channels: []processing.ChannelID{0}}); err == nil {
		t.Fatal("unknown channel accepted")
	}
	if !registry.empty() {
		t.Fatal("invalid consumer changed registry")
	}
}

func TestConsumerRegistryOwnsChannelSelectionAndRejectsEmptyNeed(t *testing.T) {
	registry := newConsumerRegistry()
	if _, err := registry.register(ConsumerDescription{}); err == nil {
		t.Fatal("empty consumer need accepted")
	}
	channels := []processing.ChannelID{processing.ChannelEyeLeftOpenness}
	if _, err := registry.register(ConsumerDescription{Channels: channels}); err != nil {
		t.Fatal(err)
	}
	channels[0] = processing.ChannelEyeRightOpenness
	got := registry.subscription(3, trackingmodel.CapabilityEye)
	if got.Eye != trackingmodel.EyeValidLeftOpenness {
		t.Fatalf("caller mutation changed subscription to %+v", got)
	}
}
