package application

import (
	"context"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/internal/tracking"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

func TestProcessingPreviewShowsDraftWithoutChangingAppliedValue(t *testing.T) {
	active, err := processing.NewPipeline(processing.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	draftConfig := processing.DefaultConfig()
	draftConfig.DefaultChannel.Tuning.Gain = 2
	draft, err := processing.NewPipeline(draftConfig)
	if err != nil {
		t.Fatal(err)
	}
	registry := newConsumerRegistry()
	id := registry.add(ConsumerDescription{Channels: []processing.ChannelID{processing.ChannelEyeLeftOpenness}})
	samples := make(chan ProcessingSnapshot, 1)
	c := &coordinator{
		pipeline: active, consumers: registry,
		previewSinks: map[uint64]*processingPreviewSink{id: {output: samples, draft: draft}},
	}
	frame := tracking.MergedFrame{
		Generation: 1, Sequence: 1, UpdatedAtNS: 100, EyeUpdatedAtNS: 100,
		Capabilities: trackingmodel.CapabilityEye, EyeSourceID: "eye",
		Eye: trackingmodel.EyeSample{Valid: trackingmodel.EyeValidLeftOpenness, LeftOpenness: 0.25},
	}
	c.process(context.Background(), frame, 100)
	select {
	case sample := <-samples:
		if len(sample.Channels) != 1 {
			t.Fatalf("preview channels = %+v", sample.Channels)
		}
		value := sample.Channels[0]
		if !value.InputValid || !value.AppliedValid || !value.DraftValid || value.Input != 0.25 || value.Applied != 0.25 || value.Draft != 0.5 {
			t.Fatalf("preview values = %+v", value)
		}
	default:
		t.Fatal("preview sample was not published")
	}
}

func TestProcessingPreviewKeepsLatestWhenConsumerIsSlow(t *testing.T) {
	output := make(chan ProcessingSnapshot, 1)
	offerProcessingSnapshot(output, ProcessingSnapshot{Revision: 1})
	offerProcessingSnapshot(output, ProcessingSnapshot{Revision: 2})
	if got := <-output; got.Revision != 2 {
		t.Fatalf("latest revision = %d, want 2", got.Revision)
	}
}
