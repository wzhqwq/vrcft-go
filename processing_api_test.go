package main

import (
	"context"
	"errors"
	"testing"

	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/internal/userconfig"
)

type processingBackendStub struct {
	*fakeSettingsBackend
	saveProcessing func(context.Context, userconfig.Loaded, userconfig.Processing, userconfig.Processing) (userconfig.SaveResult, error)
}

func (stub *processingBackendStub) Validate(candidate userconfig.Candidate) (userconfig.Candidate, error) {
	return userconfig.Normalize(candidate)
}

func (stub *processingBackendStub) SaveProcessing(ctx context.Context, loaded userconfig.Loaded, expected, proposed userconfig.Processing) (userconfig.SaveResult, error) {
	return stub.saveProcessing(ctx, loaded, expected, proposed)
}

func TestSettingsAPIProcessingGetAndValidateKeepIndependentSavedSnapshot(t *testing.T) {
	before := settingsAtRevision(4, "C:/osc")
	before.Processing = userconfig.DefaultCandidate(userconfig.Paths{DefaultOSCRoot: "C:/osc"}).Processing
	backend := &processingBackendStub{fakeSettingsBackend: &fakeSettingsBackend{loaded: userconfig.Loaded{Settings: &before}}}
	api := newSettingsAPI(backend, candidate("C:/initial"), nil)
	if _, err := api.loadForStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	saved := api.GetProcessing()
	if saved.FileRevision != 4 || saved.Problem != nil {
		t.Fatalf("GetProcessing() = %+v", saved)
	}
	draft := saved.Processing.Clone()
	draft.DefaultChannel.Tuning.Gain = 1.5
	validated := api.ValidateProcessing(draft)
	if validated.Problem != nil || validated.Processing.DefaultChannel.Tuning.Gain != 1.5 {
		t.Fatalf("ValidateProcessing() = %+v", validated)
	}
	if current := api.GetProcessing(); current.FileRevision != 4 || current.Processing.DefaultChannel.Tuning.Gain == 1.5 {
		t.Fatalf("GetProcessing() changed after validation: %+v", current)
	}
}

func TestSettingsAPIProcessingSavePreparesPersistsThenApplies(t *testing.T) {
	before := settingsAtRevision(1, "C:/osc")
	before.Processing = userconfig.DefaultCandidate(userconfig.Paths{DefaultOSCRoot: "C:/osc"}).Processing
	proposed := before.Processing.Clone()
	proposed.DefaultChannel.Tuning.Gain = 1.5
	after := before.Clone()
	after.Revision = 2
	after.Processing = proposed.Clone()
	var order []string
	backend := &processingBackendStub{fakeSettingsBackend: &fakeSettingsBackend{loaded: userconfig.Loaded{Settings: &before}}}
	backend.saveProcessing = func(_ context.Context, _ userconfig.Loaded, expected, candidate userconfig.Processing) (userconfig.SaveResult, error) {
		order = append(order, "persist")
		if expected.DefaultChannel.Tuning.Gain != before.Processing.DefaultChannel.Tuning.Gain || candidate.DefaultChannel.Tuning.Gain != 1.5 {
			t.Fatal("SaveProcessing received wrong processing snapshots")
		}
		return userconfig.SaveResult{Changed: true, Loaded: userconfig.Loaded{Settings: &after}}, nil
	}
	api := newSettingsAPI(backend, candidate("C:/initial"), nil)
	api.processingPrepare = func(wire userconfig.Processing) (processing.Config, error) {
		order = append(order, "prepare")
		return userconfig.ProcessingConfig(wire)
	}
	api.processingApply = func(_ context.Context, config processing.Config) error {
		order = append(order, "apply")
		if config.DefaultChannel.Tuning.Gain != 1.5 {
			t.Fatal("hot update received wrong config")
		}
		return nil
	}
	if _, err := api.loadForStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := api.SaveProcessing(before.Processing, proposed)
	if got.Problem != nil || !got.Applied || got.FileRevision != 2 || got.Processing.DefaultChannel.Tuning.Gain != 1.5 {
		t.Fatalf("SaveProcessing() = %+v", got)
	}
	if len(order) != 3 || order[0] != "prepare" || order[1] != "persist" || order[2] != "apply" {
		t.Fatalf("operation order = %v", order)
	}
}

func TestSettingsAPIProcessingSaveDoesNotPersistInvalidDraft(t *testing.T) {
	before := settingsAtRevision(1, "C:/osc")
	before.Processing = userconfig.DefaultCandidate(userconfig.Paths{DefaultOSCRoot: "C:/osc"}).Processing
	called := false
	backend := &processingBackendStub{fakeSettingsBackend: &fakeSettingsBackend{loaded: userconfig.Loaded{Settings: &before}}}
	backend.saveProcessing = func(context.Context, userconfig.Loaded, userconfig.Processing, userconfig.Processing) (userconfig.SaveResult, error) {
		called = true
		return userconfig.SaveResult{}, nil
	}
	api := newSettingsAPI(backend, candidate("C:/initial"), nil)
	api.processingApply = func(context.Context, processing.Config) error { return nil }
	if _, err := api.loadForStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	invalid := before.Processing.Clone()
	invalid.ActiveStaleAfterMs = 0
	got := api.SaveProcessing(before.Processing, invalid)
	if got.Problem == nil || called || got.Applied {
		t.Fatalf("SaveProcessing(invalid) = %+v, persisted=%v", got, called)
	}
}

func TestSettingsAPIProcessingSaveReportsPersistedButNotApplied(t *testing.T) {
	before := settingsAtRevision(1, "C:/osc")
	before.Processing = userconfig.DefaultCandidate(userconfig.Paths{DefaultOSCRoot: "C:/osc"}).Processing
	after := before.Clone()
	after.Revision = 2
	after.Processing.DefaultChannel.Tuning.Gain = 1.5
	backend := &processingBackendStub{fakeSettingsBackend: &fakeSettingsBackend{loaded: userconfig.Loaded{Settings: &before}}}
	backend.saveProcessing = func(context.Context, userconfig.Loaded, userconfig.Processing, userconfig.Processing) (userconfig.SaveResult, error) {
		return userconfig.SaveResult{Changed: true, Loaded: userconfig.Loaded{Settings: &after}}, nil
	}
	api := newSettingsAPI(backend, candidate("C:/initial"), nil)
	api.processingApply = func(context.Context, processing.Config) error { return errors.New("runtime update unavailable") }
	if _, err := api.loadForStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := api.SaveProcessing(before.Processing, after.Processing)
	if got.Problem == nil || got.Applied || !got.Persisted || got.FileRevision != 2 {
		t.Fatalf("SaveProcessing(apply failure) = %+v", got)
	}
	if current := api.GetProcessing(); current.FileRevision != 2 || current.Processing.DefaultChannel.Tuning.Gain != 1.5 {
		t.Fatalf("GetProcessing() lost persisted snapshot: %+v", current)
	}
}
