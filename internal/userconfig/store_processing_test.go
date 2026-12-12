package userconfig

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveProcessingMergesUnrelatedSettingsChange(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	expected := loaded.Settings.Processing.Clone()
	proposed := expected.Clone()
	proposed.DefaultChannel.Tuning.Gain = 1.5

	other := candidateFromSettings(*loaded.Settings)
	other.Avatar.FallbackPath = filepath.Join(paths.SettingsDir, "other-writer")
	if _, err := store.Save(context.Background(), loaded, other); err != nil {
		t.Fatalf("Save(other fields) error = %v", err)
	}

	result, err := store.SaveProcessing(context.Background(), loaded, expected, proposed)
	if err != nil {
		t.Fatalf("SaveProcessing() error = %v", err)
	}
	if !result.Changed || result.Loaded.Settings == nil || result.Loaded.Settings.Revision != 3 {
		t.Fatalf("SaveProcessing() = %#v, want changed revision 3", result)
	}
	if result.Loaded.Settings.Avatar.FallbackPath != other.Avatar.FallbackPath || result.Loaded.Settings.Processing.DefaultChannel.Tuning.Gain != 1.5 {
		t.Fatalf("SaveProcessing() lost merged fields: %#v", result.Loaded.Settings)
	}
	fresh, err := store.LoadOrCreate(context.Background())
	if err != nil {
		t.Fatalf("LoadOrCreate() error = %v", err)
	}
	if fresh.Settings.Revision != 3 || fresh.Settings.Avatar.FallbackPath != other.Avatar.FallbackPath || fresh.Settings.Processing.DefaultChannel.Tuning.Gain != 1.5 {
		t.Fatalf("persisted settings = %#v", fresh.Settings)
	}
}

func TestStoreSaveProcessingRejectsConcurrentProcessingChange(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	expected := loaded.Settings.Processing.Clone()
	other := candidateFromSettings(*loaded.Settings)
	other.Processing.DefaultChannel.Tuning.Gain = 1.25
	if _, err := store.Save(context.Background(), loaded, other); err != nil {
		t.Fatalf("Save(other Processing) error = %v", err)
	}
	before, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatalf("ReadFile(before) error = %v", err)
	}
	proposed := expected.Clone()
	proposed.DefaultChannel.Tuning.Gain = 1.5
	if _, err := store.SaveProcessing(context.Background(), loaded, expected, proposed); !errors.Is(err, ErrConflict) {
		t.Fatalf("SaveProcessing() error = %v, want ErrConflict", err)
	}
	after, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatalf("ReadFile(after) error = %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("conflicted save changed authoritative bytes")
	}
}

func TestStoreSaveProcessingRejectsTamperedBaselineAfterConcurrentChange(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	other := candidateFromSettings(*loaded.Settings)
	other.Processing.DefaultChannel.Tuning.Gain = 1.25
	if _, err := store.Save(context.Background(), loaded, other); err != nil {
		t.Fatalf("Save(other Processing) error = %v", err)
	}
	loaded.Settings.Processing = other.Processing.Clone()
	expected := other.Processing.Clone()
	proposed := expected.Clone()
	proposed.DefaultChannel.Tuning.Gain = 1.5
	if _, err := store.SaveProcessing(context.Background(), loaded, expected, proposed); !errors.Is(err, ErrInvalidLoadedState) {
		t.Fatalf("SaveProcessing(tampered baseline) error = %v, want ErrInvalidLoadedState", err)
	}
}

func TestStoreSaveProcessingNoOpReturnsLatestUnrelatedSettings(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	expected := loaded.Settings.Processing.Clone()
	other := candidateFromSettings(*loaded.Settings)
	other.Avatar.FallbackPath = filepath.Join(paths.SettingsDir, "new")
	if _, err := store.Save(context.Background(), loaded, other); err != nil {
		t.Fatalf("Save(other fields) error = %v", err)
	}
	before, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatalf("ReadFile(before) error = %v", err)
	}
	result, err := store.SaveProcessing(context.Background(), loaded, expected, expected.Clone())
	if err != nil {
		t.Fatalf("SaveProcessing(no-op) error = %v", err)
	}
	if result.Changed || result.Loaded.Settings.Revision != 2 || result.Loaded.Settings.Avatar.FallbackPath != other.Avatar.FallbackPath {
		t.Fatalf("SaveProcessing(no-op) = %#v", result)
	}
	after, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatalf("ReadFile(after) error = %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("no-op changed authoritative bytes")
	}
}

func TestStoreSaveProcessingRejectsSameByteReplacement(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	data, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := os.CreateTemp(paths.SettingsDir, ".identity-*.tmp")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(replacement.Name())
	if _, err := replacement.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := replacement.Close(); err != nil {
		t.Fatal(err)
	}
	if err := replaceSettingsFile(replacement.Name(), paths.SettingsFile); err != nil {
		t.Fatal(err)
	}
	expected := loaded.Settings.Processing.Clone()
	proposed := expected.Clone()
	proposed.DefaultChannel.Tuning.Gain = 1.5
	if _, err := store.SaveProcessing(context.Background(), loaded, expected, proposed); !errors.Is(err, ErrConflict) {
		t.Fatalf("SaveProcessing() error = %v, want ErrConflict", err)
	}
}

func TestStoreSaveProcessingRejectsInterveningWriteBeforeReplacement(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	expected := loaded.Settings.Processing.Clone()
	proposed := expected.Clone()
	proposed.DefaultChannel.Tuning.Gain = 1.5
	external := candidateFromSettings(*loaded.Settings)
	external.Avatar.FallbackPath = filepath.Join(paths.SettingsDir, "external")
	externalDocument := Settings{SchemaVersion: SchemaVersion, Revision: 2, Avatar: external.Avatar, Plugins: external.Plugins, Processing: external.Processing, OSC: external.OSC}
	externalBytes, err := encodeSettingsDocument(externalDocument)
	if err != nil {
		t.Fatal(err)
	}
	create := store.ops.createTemp
	store.ops.createTemp = func(dir, pattern string) (storeFile, error) {
		if err := os.WriteFile(paths.SettingsFile, externalBytes, 0o600); err != nil {
			return nil, err
		}
		return create(dir, pattern)
	}
	if _, err := store.SaveProcessing(context.Background(), loaded, expected, proposed); !errors.Is(err, ErrConflict) {
		t.Fatalf("SaveProcessing() error = %v, want ErrConflict", err)
	}
	got, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(externalBytes) {
		t.Fatal("intervening write was overwritten")
	}
}

func TestStoreSaveProcessingRejectsInvalidDraftWithoutWriting(t *testing.T) {
	paths := testStorePaths(t)
	store, loaded := loadedStore(t, paths)
	expected := loaded.Settings.Processing.Clone()
	proposed := expected.Clone()
	proposed.ActiveStaleAfterMs = 0
	before, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveProcessing(context.Background(), loaded, expected, proposed); err == nil {
		t.Fatal("SaveProcessing() accepted invalid draft")
	}
	after, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("invalid draft changed authoritative bytes")
	}
}
