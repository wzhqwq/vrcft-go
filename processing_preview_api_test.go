package main

import (
	"context"
	"testing"
	"time"

	"github.com/wzhqwq/vrcft-go/internal/application"
	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/internal/userconfig"
)

func TestSettingsAPIProcessingPreviewEmitsNamedSampleAndStops(t *testing.T) {
	api := newSettingsAPI(nil, userconfig.Candidate{}, nil)
	source := make(chan application.ProcessingSnapshot, 1)
	events := make(chan ProcessingSampleEvent, 2)
	stopped := make(chan uint64, 1)
	api.previewStart = func(_ context.Context, description application.ConsumerDescription, draft *processing.Config) (uint64, <-chan application.ProcessingSnapshot, error) {
		if draft != nil || len(description.Channels) != 1 || description.Channels[0] != processing.ChannelEyeLeftOpenness {
			t.Fatalf("Start preview args = %+v, draft=%v", description, draft)
		}
		return 7, source, nil
	}
	api.previewStop = func(_ context.Context, id uint64) error { stopped <- id; return nil }
	api.previewEmit = func(_ context.Context, event ProcessingSampleEvent) { events <- event }
	started := api.StartProcessingPreview([]string{"eye.left_openness"}, nil)
	if started.Problem != nil || started.Token != 7 {
		t.Fatalf("StartProcessingPreview() = %+v", started)
	}
	source <- application.ProcessingSnapshot{Generation: 3, Revision: 9, AtNS: 123, Channels: []application.ProcessingChannelSample{{Channel: processing.ChannelEyeLeftOpenness, Input: .4, InputValid: true, Applied: .5, AppliedValid: true}}}
	select {
	case event := <-events:
		if event.Token != 7 || event.Generation != 3 || len(event.Channels) != 1 || event.Channels[0].Channel != "eye.left_openness" || event.Channels[0].Applied != .5 {
			t.Fatalf("emitted event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("preview sample was not emitted")
	}
	if stoppedResponse := api.StopProcessingPreview(7); stoppedResponse.Problem != nil {
		t.Fatalf("StopProcessingPreview() = %+v", stoppedResponse)
	}
	if id := <-stopped; id != 7 {
		t.Fatalf("stopped id = %d", id)
	}
	source <- application.ProcessingSnapshot{Generation: 4}
	select {
	case event := <-events:
		t.Fatalf("sample emitted after stop: %+v", event)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSettingsAPIProcessingPreviewRejectsUnknownChannelBeforeStart(t *testing.T) {
	api := newSettingsAPI(nil, userconfig.Candidate{}, nil)
	called := false
	api.previewStart = func(context.Context, application.ConsumerDescription, *processing.Config) (uint64, <-chan application.ProcessingSnapshot, error) {
		called = true
		return 0, nil, nil
	}
	if got := api.StartProcessingPreview([]string{"unknown"}, nil); got.Problem == nil || called {
		t.Fatalf("StartProcessingPreview(unknown) = %+v, called=%v", got, called)
	}
}

func TestSettingsAPIProcessingPreviewUpdatesDraftAndCloseJoinsForwarder(t *testing.T) {
	api := newSettingsAPI(nil, userconfig.Candidate{}, nil)
	source := make(chan application.ProcessingSnapshot)
	api.previewStart = func(_ context.Context, _ application.ConsumerDescription, draft *processing.Config) (uint64, <-chan application.ProcessingSnapshot, error) {
		if draft == nil {
			t.Fatal("draft preview was not prepared")
		}
		return 11, source, nil
	}
	api.previewUpdate = func(_ context.Context, id uint64, config processing.Config) error {
		if id != 11 || config.DefaultChannel.Tuning.Gain != 1.5 {
			t.Fatalf("Update preview id=%d config=%+v", id, config)
		}
		return nil
	}
	api.previewEmit = func(context.Context, ProcessingSampleEvent) {}
	draft := userconfig.DefaultCandidate(userconfig.Paths{DefaultOSCRoot: "C:/osc"}).Processing
	if got := api.StartProcessingPreview([]string{"eye.left_openness"}, &draft); got.Problem != nil || got.Token != 11 {
		t.Fatalf("StartProcessingPreview(draft) = %+v", got)
	}
	draft.DefaultChannel.Tuning.Gain = 1.5
	if got := api.UpdateProcessingPreview(11, draft); got.Problem != nil {
		t.Fatalf("UpdateProcessingPreview() = %+v", got)
	}
	done := make(chan struct{})
	go func() { api.close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("API close did not stop preview forwarder")
	}
}
