# Processing Workbench Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give Processing its own editable page, consumer-driven live previews without an Avatar, and processing-only saves that apply to the running backend.

**Architecture:** The coordinator owns a channel-requirement consumer registry and a serialized active pipeline. UI preview clients register bounded consumers and evaluate unsaved settings in a separate pipeline. A processing-only save merges into the authoritative settings document and swaps a prepared pipeline without restarting.

**Tech Stack:** Go, Wails, Svelte 5, TypeScript, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-09-processing-workbench-design.md`

## Global Constraints

- Preserve existing processing channel IDs and persisted settings shape.
- Preserve OSC catalog and Avatar plan generation safety while giving tracking subscriptions their own generation.
- Use a repository-local absolute `GOCACHE` for every Go build, test, vet, run, or generate command.
- Support English and Simplified Chinese and the 640×480 minimum window.
- Do not run or refresh the archived project status system.

## File map

- `internal/application/consumers.go`: consumer registry, channel union, subscription projection, bounded delivery.
- `internal/application/install.go`, `coordinator.go`, `app.go`: remove Avatar-only ownership of tracking/plugin subscriptions, run processing for consumers, hot-swap pipeline.
- `internal/userconfig/store.go`: processing-only merge and persistence with conflict check.
- `processing_api.go` and Wails binding files in the root package: typed Processing API and events.
- `frontend/src/lib/modules/processing/`: independent draft, save, preview, and overview state.
- `frontend/src/pages/ProcessingPage.svelte`, `frontend/src/lib/patterns/processing/`: editing, preview, overview, and charts.
- `frontend/src/App.svelte`, `frontend/src/pages/SettingsPage.svelte`, navigation/copy/Wails ports: new page and removal of old processing form.
- `docs/project/packages/`, `docs/project/subsystems/frontend.md`: current ownership and checks.

## Review Focus

- A preview consumer without an Avatar must activate only enabled compatible plugins and receive data.
- Adding or removing a preview while OSC runs must not lose OSC-required channels or publish an old frame.
- Saving Processing after unrelated Settings edits must preserve those edits without a false conflict.
- Invalid draft values and delayed UI consumers must never block OSC or produce unbounded queues.
- Leaving Processing after a failed save must retain the draft and stay on the page.

---

### Task 1: Channel requirements and consumer registry

**Files:** `internal/application/consumers.go`, `internal/application/consumers_test.go`, `internal/avatar/plan.go` (read-only or minimal adapter change).

**Interfaces:** Produce `ConsumerDescription{Channels []processing.ChannelID, LipActivity bool, Kind ConsumerKind}` and a registry that returns the union as `pluginapi.Subscription` detail masks, with a caller-owned generation.

- [ ] Write tests for eye X/Y projection, expression projection, Lip activity, duplicate IDs, empty requirements, consumer removal, and union stability.
- [ ] Run `go test ./internal/application -run 'TestConsumer'` and observe failure.
- [ ] Implement registry and channel-to-subscription conversion, preserving exact eye and expression masks.
- [ ] Run the focused tests, then `go test ./internal/application`.

### Task 2: Consumer-driven coordinator and plugin lifecycle

**Files:** `internal/application/install.go`, `coordinator.go`, `app.go`, `coordinator_test.go`, `install_test.go`, `integration_test.go`.

**Interfaces:** Consume Task 1 registry; expose serialized register/update/remove commands and a tracking generation independent of `avatar.Plan.Generation()`.

- [ ] Write tests for preview-only operation without Avatar, enabled preference, union changes while OSC is active, last-consumer removal, stale frame rejection, and OSC plan replacement.
- [ ] Run focused tests and observe failure.
- [ ] Move tracking generation/subscription reconciliation out of Avatar-only installation; make OSC one consumer and run the pipeline whenever the registry is nonempty.
- [ ] Run `go test ./internal/application ./internal/tracking ./internal/plugins` with fixed `GOCACHE`.

### Task 3: Processing-only durable save and active hot swap

**Files:** `internal/userconfig/store.go`, `internal/userconfig/store_test.go`, `internal/application/app.go`, `internal/application/coordinator.go`, related tests.

**Interfaces:** `SaveProcessing(ctx, expectedProcessing, proposed)` validates and merges only Processing into latest settings; coordinator accepts a prevalidated replacement `*processing.Pipeline` on its command channel and acknowledges after atomic swap.

- [ ] Write tests for successful no-restart save, unrelated Settings write, same-field conflict, failed persistence, invalid config, frame-boundary swap, and reset filter history.
- [ ] Run focused tests and observe failure.
- [ ] Implement store merge and serialized active-pipeline replacement; report success only after durable save and active swap.
- [ ] Run `go test ./internal/userconfig ./internal/application ./internal/processing` with fixed `GOCACHE`.

### Task 4: Bounded live preview API

**Files:** `internal/application/consumers.go`, `internal/application/preview.go`, root `processing_api.go`, Wails bindings and tests.

**Interfaces:** Versioned API for get/validate/save processing, start/update/stop preview consumer, and subscribe to latest-only typed samples. Samples include input, draft, and active values for requested IDs, validity, time, and revisions.

- [ ] Write Go tests for draft-pipeline isolation, no-Avatar previews, disabled previews, invalid drafts, generation changes, UI backpressure, and release on cancellation.
- [ ] Run focused tests and observe failure.
- [ ] Implement bounded sample projection and coalescing; generate Wails bindings using the repository's generator and inspect the diff.
- [ ] Run relevant root and application tests plus binding checks with fixed `GOCACHE`.

### Task 5: Independent frontend draft and navigation

**Files:** `frontend/src/lib/modules/processing/`, `frontend/src/lib/wails/{ports,production,types}.ts`, `frontend/src/App.svelte`, `frontend/src/pages/{ProcessingPage,SettingsPage}.svelte`, navigation and copy files.

**Interfaces:** Processing module owns saved/draft state, field errors, save operation, preview consumer lifecycle; App guards top-level departure with save/discard/stay.

- [ ] Write Vitest tests for independent Processing and Settings drafts, conflict/failed-save retention, preview debounce, start/stop, and dirty navigation.
- [ ] Run focused Vitest tests and observe failure.
- [ ] Add Processing top-level page with three internal tabs, move forms out of Settings, and connect typed Processing Wails port.
- [ ] Run `pnpm test` and `pnpm check` from `frontend`.

### Task 6: Bulk editor, ranges, selected preview, and overview

**Files:** `frontend/src/lib/patterns/processing/`, `frontend/src/lib/patterns/settings/{channels,ChannelSelector}.ts` or `.svelte`, `frontend/src/pages/ProcessingPage.svelte`, tests and copy files.

**Interfaces:** Bulk application produces per-channel overrides; scalar and X/Y visual components consume typed samples.

- [ ] Write tests for group/Left-Right/X-Y selection, mixed-value bulk editing, slider and exact-number sync, invalid intermediate input, preview channel selection, stale samples, and plot coordinates.
- [ ] Run focused Vitest tests and observe failure.
- [ ] Implement editor and visuals with visible bounds, units, 2D X/Y pairs, aligned Left/Right columns, unpaired bottom section, and 640×480 stacking.
- [ ] Run frontend unit, accessibility, browser, check, and build gates specified by `frontend/package.json` and subsystem docs.

### Task 7: Integration evidence and documentation

**Files:** `docs/project/packages/`, `docs/project/subsystems/frontend.md`, `docs/project/subsystems/end-to-end.md`, integration tests.

- [ ] Add integration tests covering consumer-only plugin input, OSC and preview coexistence, processing save while running, and unsubscribe cleanup.
- [ ] Run the relevant Go integration, race, and vet checks with fixed `GOCACHE`; inspect frontend and generated-binding diffs.
- [ ] Update package/subsystem contracts and run `git diff --check` and a final targeted test pass.
