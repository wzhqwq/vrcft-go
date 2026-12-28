---
id: internal-plugins
kind: go-package
path: internal/plugins
milestone: M2
depends_on: [internal-plugincontainment, internal-pluginaccess, internal-ipc, pkg-protocol, pkg-trackingmodel]
checks:
  - id: package-tests
    description: Plugin manager package tests pass
    type: command
    command: go-test
    args: [./internal/plugins]
    weight: 3
    required: true
  - id: package-race-tests
    description: Plugin manager package race tests pass
    type: command
    command: go-test-race
    args: [./internal/plugins]
    weight: 3
    required: true
  - id: manifest-tests
    description: Manifest validation rejection test exists
    type: symbol
    path: internal/plugins/manifest_test.go
    pattern: '(?m)^func TestManifestValidateRejectsInvalidFields\('
    weight: 1
    required: true
  - id: catalog-tests
    description: Builtin and development catalog test exists
    type: symbol
    path: internal/plugins/catalog_test.go
    pattern: '(?m)^func TestDirectoryCatalogSortsAndLabelsSources\('
    weight: 1
    required: true
  - id: handshake-tests
    description: Host Hello Initialize Ready handshake test exists
    type: symbol
    path: internal/plugins/handshake_test.go
    pattern: '(?m)^func TestHostHandshakeHelloInitializeReady\('
    weight: 2
    required: true
  - id: direct-frame-sink-tests
    description: Direct plugin ID and generation FrameSink test exists
    type: symbol
    path: internal/plugins/session_test.go
    pattern: '(?m)^func TestPluginSessionRoutesRuntimeMessagesAndRejectsWrongDirection\('
    weight: 2
    required: true
  - id: no-frame-events
    description: Bounded manager events do not reintroduce EventPluginFrame
    type: not_placeholder
    path: internal/plugins/events.go
    patterns: ['EventPluginFrame']
    weight: 1
    required: true
  - id: supervisor-restart-tests
    description: Finite supervisor restart test exists
    type: symbol
    path: internal/plugins/supervisor_test.go
    pattern: '(?m)^func TestPluginSupervisorFiniteRestartAndStableReset\('
    weight: 2
    required: true
  - id: windows-integration-tests
    description: Windows real-process plugin integration tests exist
    type: file
    path: internal/plugins/integration_test.go
    weight: 2
    required: true
  - id: no-installer-placeholder
    description: Deferred distribution installer API has not been reintroduced
    type: not_placeholder
    path: internal/plugins/api.go
    patterns: ['(?m)^type Installer\b', '(?m)^func NewInstaller\b', '(?m)^func .*Install\b']
    weight: 1
    required: true
blockers:
  - check: package-tests
    blocks: [M2, M6]
---
# Package: internal/plugins

Exhausting the retry budget pauses the matching grant and rotates the review token. Fresh authorization allows a new retry budget. Manual integrity checks serialize with control operations for the displayed installation. A changed or unreadable authorized installation loses its grant and stops without changing the enabled preference. Checks never start a process.

SafeMode forces the initial supervisor preference off without rewriting the saved preference. Reject enable, grant, restart and trial replacement in this mode. Keep disable, revocation and uninstall available. Pending cleanup entries cannot acquire a grant.

The manager passes host-selected repository provenance to installation and trial preparation. Origin has no role in mode choice or authorization. See [plugin repositories](../../plugin-repositories.md).

The optional manifest configForm declares bounded integer, boolean and choice settings. The manager checks writes, retained settings reuse and replacement compatibility. Snapshot copies own their bounds and option slices. See the [form contract](../../plugin-forms.md).

## Purpose
Discover configured builtin and development plugins, retain their user preferences, and supervise each plugin process as an authenticated Host session.

## Responsibilities
Validate manifests and catalog roots; maintain persistent enable/configuration preferences; construct fresh IPC credentials and process environments; perform the Host handshake, including metadata-only Lip capability negotiation; serialize session writes and controls; publish direct tracking frames; emit bounded lifecycle, status, and log events; and apply finite restart policy.

## Non-responsibilities
Vendor device implementation runs in plugin processes. Frame ordering, generation rejection, routing, and merging belong to `internal/tracking`. Numeric Lip payload, Expression-to-Lip mapping, package installation, updates, signing, marketplace/catalog distribution, and third-party SDK delivery are deliberately deferred.

## Current implementation
Directory discovery scans the configured builtin and development roots, labels their source, rejects duplicate IDs, links, unsafe entrypoints, and malformed or oversized manifests, and returns deterministic results. Missing roots contribute no plugins, allowing a standalone executable without a plugins directory. An existing non-directory or unreadable root remains an error in normal mode. Manifest validation and Hello/Initialize/Ready negotiation accept Lip-only capability value 4 without introducing a numeric payload. The manager loads preferences, creates independent supervisors, preserves preferences for temporarily unavailable plugins, and assigns every launch a positive manager-wide monotonic session identity. Each launch owns a fresh named-pipe endpoint and token and manages process lifecycle through graceful shutdown and kill fallback.

Plugin preferences persist a UTC `InstalledAt` at first discovery and a UTC `LastEnabledAt` only when a manual enable changes a disabled preference to enabled. Automatic starts and repeated enables retain the prior time. Both fields are copied into runtime snapshots for overview ordering; plugin-private configuration remains separate. The development preference format was replaced directly because there has been no public release.

The supervisor retains the latest plugin-reported device status in each runtime snapshot. Status changes use the reliable callback path and publish a fresh snapshot immediately; launch, stop, and disable clear stale device status. This lets the UI show unavailable tracking even when no Avatar currently consumes the plugin.

Plugin manifests may include a plain-text `troubleshooting` object with both `en-US` and `zh-CN` step arrays. Each locale must have one to eight steps, each nonblank and at most 512 UTF-8 bytes. The supervisor copies validated steps into runtime snapshots so the UI can show plugin-authored help without a new process protocol.
## Public/internal interfaces
`Manager`, `FrameSink`, `Catalog`, `Store`, `Manifest`, `InstalledPlugin`, runtime snapshots, events, process abstractions, and restart policy are internal Host contracts. `RuntimeSnapshot.SessionID` identifies the current or most recently lost launch and changes across restarts, including same-plugin supervisor recreation. `FrameSink.Submit(pluginID, generation, frame)` is the generation-bearing handoff to tracking.

## Owned data
The JSON store persists only `PluginPreference.Enabled` and configuration, with defensive copies and atomic replacement. Supervisor and session state—PID, lifecycle, credentials, heartbeats, active state, subscription, counters, and timestamps—is ephemeral; active and subscription are Host/avatar-session inputs and are never persisted.

## Dependencies
Uses `internal/ipc` for protected one-shot local transport and `pkg/protocol`, `pkg/pluginapi`, and `pkg/trackingmodel` for the versioned session and frame contracts.

## Concurrency and lifecycle
Each plugin has a serialized supervisor and an isolated session, so one failure does not interrupt peers. The session admits bounded pending controls during handshake; after the handshake, runtime outbound protocol messages and controls route through one writer and use a bounded shutdown sequence. An inactive control is remotely reasserted even when local state is already inactive, so compensation cannot collapse into an equal-state no-op. Frames bypass the manager event hub and are delivered directly to the configured `FrameSink` with plugin identity and generation. The event hub starts lazily on first subscription or successful Manager start; subscriber events remain bounded, state/status can coalesce, and logs report drops rather than blocking producers.

## Error handling
Manifest, catalog, authentication, protocol, descriptor, heartbeat, and process failures are classified into explicit states. Retryable failures use capped backoff and a finite consecutive-failure budget; incompatible failures do not restart, stable sessions reset the budget, and manual restart clears it. Shutdown joins relevant errors while bounding graceful and kill waits.

## Performance constraints
Catalog scanning is deterministic. Control and event queues are bounded, a slow event subscriber cannot block sessions, and frames avoid both event retention and an extra manager queue.

## Security boundaries

The [permission contract](../../plugin-permissions.md) applies to directory and managed installations. The gate binds a restricted grant to the resolved loopback port. Configuration writes and approval serialize per plugin. Changing the port requires revocation first. A restricted directory launch hashes files while copying them to the isolated package and compares that digest with the authorized request before startup.

The desktop manager supplies a native authorization gate. Directory plugins use the canonical root, source, installation timestamp, manifest and all regular file contents. Each scan issues a new review identifier. Confirmation and every process start recheck the files. An unapproved enabled preference is preserved while the supervisor waits. Revocation cancels the session and uses bounded shutdown. Directory grants do not isolate native code or guarantee termination of independently spawned descendants.

Catalog entries and executable paths must remain within validated roots. Manifests and settings use strict, size-bounded decoding; settings are written with secure temporary permissions and atomic replacement. Each launch injects a fresh local endpoint and session token, validates authentication and descriptor/protocol compatibility before readiness, and keeps token and configuration contents out of public error text.

## Required tests
Executable package and race tests cover manifest and builtin/dev catalog validation, Lip-only manifest and Host negotiation, Host handshake phases and secret redaction, direct FrameSink delivery with identity and generation, absence of frame events, bounded event behavior, finite supervisor restart, and process/session shutdown. `integration_test.go` is Windows-only real-process evidence for named pipes, handshake, controls, telemetry, cleanup, crashes, and bounded restart.

## Known gaps
The manager dynamically adds and removes local ZIP plugins. New installations start disabled. Authorization rechecks the managed receipt and digest on every launch. Only a managed entry may be uninstalled. An explicit restricted grant selects the AppContainer launcher, with no native fallback.

UpdatePackage serializes replacement per plugin, checks the reviewed installation and obtains a fresh grant. Pause the old supervisor without persisting a disable. Trial the candidate with cloned settings and no active subscription. Require protocol readiness independently of device connection. Persist the receipt before promotion. On failure stop the candidate and resume only an enabled, still-authorized prior installation.

## Completion definition
Builtin and development plugins can be discovered and independently supervised as authenticated, bounded Host sessions; persistent preferences survive restart, session state does not, direct generation-bearing frames reach tracking, and crashes stop after the configured finite restart budget.
