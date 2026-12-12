package application

import (
	"fmt"

	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/pkg/pluginapi"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

// ConsumerDescription states which tracking values a downstream reader needs.
// The coordinator serializes registration with subscription reconciliation.
type ConsumerDescription struct {
	Channels    []processing.ChannelID
	LipActivity bool
}

type consumerRegistry struct {
	next uint64
	items map[uint64]ConsumerDescription
}

func newConsumerRegistry() *consumerRegistry {
	return &consumerRegistry{items: make(map[uint64]ConsumerDescription)}
}

func (r *consumerRegistry) register(description ConsumerDescription) (uint64, error) {
	maxChannel := len(processing.AllChannels())
	for _, channel := range description.Channels {
		if channel == 0 || int(channel) > maxChannel {
			return 0, fmt.Errorf("unknown consumer channel %d", channel)
		}
	}
	if len(description.Channels) == 0 && !description.LipActivity {
		return 0, fmt.Errorf("consumer requires at least one channel or Lip activity")
	}
	r.next++
	owned := description
	owned.Channels = append([]processing.ChannelID(nil), description.Channels...)
	r.items[r.next] = owned
	return r.next, nil
}

func (r *consumerRegistry) add(description ConsumerDescription) uint64 {
	id, err := r.register(description)
	if err != nil {
		panic(err)
	}
	return id
}

func (r *consumerRegistry) remove(id uint64) { delete(r.items, id) }

func (r *consumerRegistry) empty() bool { return len(r.items) == 0 }

func (r *consumerRegistry) subscription(generation uint64, advertised trackingmodel.Capability) pluginapi.Subscription {
	var subscription pluginapi.Subscription
	for _, description := range r.items {
		for _, channel := range description.Channels {
			switch channel {
			case processing.ChannelEyeLeftGazeX, processing.ChannelEyeLeftGazeY:
				subscription.Eye |= trackingmodel.EyeValidLeftGaze
			case processing.ChannelEyeRightGazeX, processing.ChannelEyeRightGazeY:
				subscription.Eye |= trackingmodel.EyeValidRightGaze
			case processing.ChannelEyeLeftOpenness:
				subscription.Eye |= trackingmodel.EyeValidLeftOpenness
			case processing.ChannelEyeRightOpenness:
				subscription.Eye |= trackingmodel.EyeValidRightOpenness
			case processing.ChannelEyeLeftPupilDiameter, processing.ChannelEyeLeftPupilDilation:
				subscription.Eye |= trackingmodel.EyeValidLeftPupil
			case processing.ChannelEyeRightPupilDiameter, processing.ChannelEyeRightPupilDilation:
				subscription.Eye |= trackingmodel.EyeValidRightPupil
			default:
				if expression, ok := channel.ExpressionID(); ok {
					subscription.Expressions.Set(expression)
				}
			}
		}
		if description.LipActivity {
			subscription.Capabilities |= trackingmodel.CapabilityLip
		}
	}
	if subscription.Eye != 0 {
		subscription.Capabilities |= trackingmodel.CapabilityEye
	}
	if !subscription.Expressions.IsZero() {
		subscription.Capabilities |= trackingmodel.CapabilityExpression
	}
	subscription.Capabilities &= advertised
	if !subscription.Capabilities.Has(trackingmodel.CapabilityEye) {
		subscription.Eye = 0
	}
	if !subscription.Capabilities.Has(trackingmodel.CapabilityExpression) {
		subscription.Expressions = trackingmodel.ExpressionMask{}
	}
	if subscription.Capabilities != 0 {
		subscription.Generation = generation
	}
	return subscription
}
