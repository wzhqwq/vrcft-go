package main

import (
	"context"
	"errors"
	"math"

	"github.com/wzhqwq/vrcft-go/internal/application"
	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/internal/userconfig"
)

const eventProcessingSample = "vrcft:v1:processing-sample"

type previewSubscription struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type processingSettingsBackend interface {
	SaveProcessing(context.Context, userconfig.Loaded, userconfig.Processing, userconfig.Processing) (userconfig.SaveResult, error)
}

func prepareProcessingConfig(wire userconfig.Processing) (processing.Config, error) {
	config, err := userconfig.ProcessingConfig(wire)
	if err != nil {
		return processing.Config{}, err
	}
	if _, err := processing.NewPipeline(config); err != nil {
		return processing.Config{}, err
	}
	return config, nil
}

// GetProcessing returns only the saved Processing snapshot for an independent draft.
func (api *SettingsAPI) GetProcessing() ProcessingResponse {
	settings := api.Get()
	return ProcessingResponse{Revision: settings.Revision, UpdatedAt: settings.UpdatedAt, FileRevision: settings.FileRevision, Processing: settings.Settings.Processing.Clone(), Problem: settings.Problem}
}

// ValidateProcessing validates a draft without changing the loaded token or file.
func (api *SettingsAPI) ValidateProcessing(proposed userconfig.Processing) ProcessingValidationResponse {
	if err := userconfig.ValidateCandidateBounds(userconfig.Candidate{Processing: proposed}); err != nil {
		envelope := api.store.snapshot()
		problem := sanitizeProblem(err, envelope.Revision)
		return processingValidationResponse(envelope, envelope.Value.settings.Processing, &problem)
	}
	if err := api.admit(context.Background()); err != nil {
		envelope := api.store.snapshot()
		return processingValidationResponse(envelope, envelope.Value.settings.Processing, unavailableSettingsProblem(envelope.Revision))
	}
	defer api.releaseAdmission()
	envelope := api.store.snapshot()
	if api.backend == nil || !api.hasLoaded || api.loaded.Invalid {
		return processingValidationResponse(envelope, envelope.Value.settings.Processing, unavailableSettingsProblem(envelope.Revision))
	}
	candidate := envelope.Value.settings.Clone()
	candidate.Processing = proposed.Clone()
	normalized, err := api.backend.Validate(candidate)
	if api.closed.Load() {
		return processingValidationResponse(envelope, envelope.Value.settings.Processing, unavailableSettingsProblem(envelope.Revision))
	}
	if err != nil {
		problem := sanitizeProblem(err, envelope.Revision)
		return processingValidationResponse(envelope, envelope.Value.settings.Processing, &problem)
	}
	if err := userconfig.ValidateCandidateBounds(normalized); err != nil {
		problem := sanitizeProblem(err, envelope.Revision)
		return processingValidationResponse(envelope, envelope.Value.settings.Processing, &problem)
	}
	return processingValidationResponse(envelope, normalized.Processing, nil)
}

// SaveProcessing persists only Processing, then applies the prepared runtime
// configuration. Persisted and Applied expose a post-persistence apply failure.
func (api *SettingsAPI) SaveProcessing(expected, proposed userconfig.Processing) ProcessingSaveResponse {
	for _, value := range []userconfig.Processing{expected, proposed} {
		if err := userconfig.ValidateCandidateBounds(userconfig.Candidate{Processing: value}); err != nil {
			envelope := api.store.snapshot()
			problem := sanitizeProblem(err, envelope.Revision)
			return processingSaveResponse(envelope, false, false, &problem)
		}
	}
	if err := api.admit(context.Background()); err != nil {
		envelope := api.store.snapshot()
		return processingSaveResponse(envelope, false, false, unavailableSettingsProblem(envelope.Revision))
	}
	defer api.releaseAdmission()
	envelope := api.store.snapshot()
	backend, ok := api.backend.(processingSettingsBackend)
	if !ok || !api.hasLoaded || api.loaded.Invalid || api.processingApply == nil {
		return processingSaveResponse(envelope, false, false, unavailableSettingsProblem(envelope.Revision))
	}
	candidate := envelope.Value.settings.Clone()
	candidate.Processing = proposed.Clone()
	normalized, err := api.backend.Validate(candidate)
	if err != nil {
		problem := sanitizeProblem(err, envelope.Revision)
		return processingSaveResponse(envelope, false, false, &problem)
	}
	config, err := api.processingPrepare(normalized.Processing)
	if err != nil {
		problem := sanitizeProblem(err, envelope.Revision)
		return processingSaveResponse(envelope, false, false, &problem)
	}
	ctx, cancel := api.operationContext(context.Background())
	defer cancel()
	result, err := backend.SaveProcessing(ctx, cloneSettingsLoadedForAPI(api.loaded), expected.Clone(), normalized.Processing.Clone())
	if err != nil {
		if api.closed.Load() || ctx.Err() != nil {
			return processingSaveResponse(envelope, false, false, unavailableSettingsProblem(envelope.Revision))
		}
		problem := sanitizeProblem(err, envelope.Revision)
		return processingSaveResponse(envelope, false, false, &problem)
	}
	if err := validateSettingsLoadedBounds(result.Loaded); err != nil {
		problem := sanitizeProblem(err, envelope.Revision)
		return processingSaveResponse(envelope, true, false, &problem)
	}
	api.loaded = cloneSettingsLoadedForAPI(result.Loaded)
	api.hasLoaded = true
	if result.Changed || result.Loaded.Settings != nil && result.Loaded.Settings.Revision != envelope.Value.fileRevision {
		envelope = api.store.update(settingsSnapshotFromLoaded(result.Loaded), nil)
	}
	if err := api.processingApply(ctx, config); err != nil {
		problem := sanitizeProblem(err, envelope.Revision)
		return processingSaveResponse(envelope, true, false, &problem)
	}
	return processingSaveResponse(envelope, true, true, nil)
}

func processingValidationResponse(envelope moduleEnvelope[settingsSnapshot], value userconfig.Processing, problem *Problem) ProcessingValidationResponse {
	return ProcessingValidationResponse{Revision: envelope.Revision, UpdatedAt: envelope.UpdatedAt, Processing: value.Clone(), Problem: cloneProblem(problem)}
}

func processingSaveResponse(envelope moduleEnvelope[settingsSnapshot], persisted, applied bool, problem *Problem) ProcessingSaveResponse {
	return ProcessingSaveResponse{Revision: envelope.Revision, UpdatedAt: envelope.UpdatedAt, FileRevision: envelope.Value.fileRevision, Processing: envelope.Value.settings.Processing.Clone(), Persisted: persisted, Applied: applied, Problem: cloneProblem(problem)}
}

// StartProcessingPreview registers one selected-channel or overview consumer.
func (api *SettingsAPI) StartProcessingPreview(channels []string, draft *userconfig.Processing) ProcessingPreviewResponse {
	revision := api.store.snapshot().Revision
	if len(channels) == 0 || len(channels) > userconfig.MaxSettingsOverrides {
		problem := sanitizeProblem(&userconfig.ValidationError{Field: "channels", Err: errors.New("invalid channel count")}, revision)
		return ProcessingPreviewResponse{Problem: &problem}
	}
	ids := make([]processing.ChannelID, 0, len(channels))
	seen := make(map[processing.ChannelID]bool, len(channels))
	for _, name := range channels {
		id, err := userconfig.ProcessingChannelID(name)
		if err != nil || seen[id] {
			problem := sanitizeProblem(&userconfig.ValidationError{Field: "channels", Err: errors.New("unknown or duplicate channel")}, revision)
			return ProcessingPreviewResponse{Problem: &problem}
		}
		seen[id] = true
		ids = append(ids, id)
	}
	var config *processing.Config
	if draft != nil {
		prepared, err := prepareProcessingConfig(*draft)
		if err != nil {
			problem := sanitizeProblem(err, revision)
			return ProcessingPreviewResponse{Problem: &problem}
		}
		config = &prepared
	}
	if err := api.admit(context.Background()); err != nil {
		return ProcessingPreviewResponse{Problem: unavailableSettingsProblem(revision)}
	}
	defer api.releaseAdmission()
	if api.previewStart == nil || api.previewEmit == nil {
		return ProcessingPreviewResponse{Problem: unavailableSettingsProblem(revision)}
	}
	ctx, cancel := api.operationContext(context.Background())
	defer cancel()
	id, source, err := api.previewStart(ctx, application.ConsumerDescription{Channels: ids}, config)
	if err != nil {
		problem := sanitizeProblem(err, revision)
		return ProcessingPreviewResponse{Problem: &problem}
	}
	if id == 0 || source == nil {
		problem := sanitizeProblem(application.ErrInvalidLifecycle, revision)
		return ProcessingPreviewResponse{Problem: &problem}
	}
	streamCtx, streamCancel := context.WithCancel(api.lifecycle)
	stream := previewSubscription{cancel: streamCancel, done: make(chan struct{})}
	api.previewStreams[id] = stream
	api.previewWG.Add(1)
	go func() {
		defer api.previewWG.Done()
		defer close(stream.done)
		for {
			select {
			case <-streamCtx.Done():
				return
			case sample, ok := <-source:
				if !ok {
					return
				}
				if streamCtx.Err() != nil {
					return
				}
				event := processingSampleEvent(id, sample)
				event.Revision = api.store.snapshot().Value.fileRevision
				api.previewEmit(streamCtx, event)
			}
		}
	}()
	return ProcessingPreviewResponse{Token: id}
}

func (api *SettingsAPI) UpdateProcessingPreview(id uint64, draft userconfig.Processing) ProcessingPreviewResponse {
	revision := api.store.snapshot().Revision
	config, err := prepareProcessingConfig(draft)
	if err != nil {
		problem := sanitizeProblem(err, revision)
		return ProcessingPreviewResponse{Token: id, Problem: &problem}
	}
	if err := api.admit(context.Background()); err != nil {
		return ProcessingPreviewResponse{Token: id, Problem: unavailableSettingsProblem(revision)}
	}
	defer api.releaseAdmission()
	if _, ok := api.previewStreams[id]; !ok || api.previewUpdate == nil {
		return ProcessingPreviewResponse{Token: id, Problem: unavailableSettingsProblem(revision)}
	}
	ctx, cancel := api.operationContext(context.Background())
	defer cancel()
	if err := api.previewUpdate(ctx, id, config); err != nil {
		problem := sanitizeProblem(err, revision)
		return ProcessingPreviewResponse{Token: id, Problem: &problem}
	}
	return ProcessingPreviewResponse{Token: id}
}

func (api *SettingsAPI) StopProcessingPreview(id uint64) ProcessingPreviewResponse {
	revision := api.store.snapshot().Revision
	if err := api.admit(context.Background()); err != nil {
		return ProcessingPreviewResponse{Token: id, Problem: unavailableSettingsProblem(revision)}
	}
	defer api.releaseAdmission()
	stream, ok := api.previewStreams[id]
	if !ok || api.previewStop == nil {
		return ProcessingPreviewResponse{Token: id, Problem: unavailableSettingsProblem(revision)}
	}
	delete(api.previewStreams, id)
	stream.cancel()
	ctx, cancel := api.operationContext(context.Background())
	defer cancel()
	err := api.previewStop(ctx, id)
	<-stream.done
	if err != nil {
		problem := sanitizeProblem(err, revision)
		return ProcessingPreviewResponse{Token: id, Problem: &problem}
	}
	return ProcessingPreviewResponse{Token: id}
}

func processingSampleEvent(id uint64, sample application.ProcessingSnapshot) ProcessingSampleEvent {
	event := ProcessingSampleEvent{Token: id, Generation: sample.Generation, AtNS: sample.AtNS, Warmup: sample.Warmup, Channels: make([]ProcessingChannelSampleDTO, 0, len(sample.Channels))}
	for _, channel := range sample.Channels {
		name, ok := userconfig.ProcessingChannelName(channel.Channel)
		if !ok {
			continue
		}
		value := ProcessingChannelSampleDTO{Channel: name, Input: channel.Input, InputValid: channel.InputValid, Applied: channel.Applied, AppliedValid: channel.AppliedValid, Draft: channel.Draft, DraftValid: channel.DraftValid}
		if math.IsNaN(float64(value.Input)) || math.IsInf(float64(value.Input), 0) {
			value.Input, value.InputValid = 0, false
		}
		if math.IsNaN(float64(value.Applied)) || math.IsInf(float64(value.Applied), 0) {
			value.Applied, value.AppliedValid = 0, false
		}
		if math.IsNaN(float64(value.Draft)) || math.IsInf(float64(value.Draft), 0) {
			value.Draft, value.DraftValid = 0, false
		}
		event.Channels = append(event.Channels, value)
	}
	return event
}
