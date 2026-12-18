---
id: root
kind: go-package
path: .
milestone: M7
depends_on: [internal-application, internal-userconfig, internal-picoconnect, internal-steamlink]
checks:
  - id: package-builds
    description: Root application builds
    type: command
    command: go-test-build
    args: [.]
    weight: 2
    required: true
  - id: package-tests
    description: Root lifecycle and API tests pass
    type: command
    command: go-test
    args: [.]
    weight: 3
    required: true
  - id: wails-config
    description: Wails configuration artifact exists
    type: file
    path: wails.json
    weight: 1
    required: true
  - id: backend-lifecycle-owned
    description: Root owns and invokes the composed Application lifecycle
    type: symbol
    path: app.go
    pattern: '(?s)func productionOwnedBackend\(config application\.Config\).*backend, err := application\.NewApp\(config\).*return backend, backend, err.*type App struct\s*\{.*backend\s+\*application\.Application\s*backendOps\s+backendOperations.*func \(a \*App\) startup\(parent context\.Context\) \{.*backend, operations, err := a\.deps\.newBackend\(config\).*a\.backend = backend\s*a\.backendOps = operations.*operations\.Start\(op\.ctx\).*func \(a \*App\) shutdown\(context\.Context\) \{.*operations := a\.backendOps.*operations\.Close\(closeCtx\)'
    weight: 2
    required: true
  - id: wails-lifecycle-callbacks
    description: Wails registers the owned backend startup and shutdown callbacks
    type: symbol
    path: main.go
    pattern: '(?s)wails\.Run\(&options\.App\{.*OnStartup:\s*app\.startup,.*OnShutdown:\s*app\.shutdown,'
    weight: 1
    required: true
  - id: wails-bind-allowlist
    description: Wails binds exactly Runtime, Plugins, and Settings APIs without the root App
    type: symbol
    path: main.go
    pattern: '(?s)Bind:\s*\[\]interface\{\}\s*\{\s*app\.runtime,\s*app\.plugins,\s*app\.settings,\s*\},'
    weight: 2
    required: true
  - id: backend-prerequisite-integration
    description: M7 backend prerequisite interfaces have a cross-package fixture
    type: symbol
    path: m7_backend_integration_test.go
    pattern: '(?m)^func TestM7BackendPrerequisiteInterfacesEndToEnd\('
    weight: 2
    required: true
blockers:
  - check: package-builds
    blocks: [M7]
  - check: backend-lifecycle-owned
    blocks: [M7]
  - check: wails-lifecycle-callbacks
    blocks: [M7]
  - check: wails-bind-allowlist
    blocks: [M7]
  - check: backend-prerequisite-integration
    blocks: [M7]
---
# Package: root

The desktop --safe-mode argument applies to one process. PluginsAPI.List exposes safeMode for the session and cleanupPending on affected cards.

The plugin list exposes hasConfigForm. GetConfig returns a cloned form and saved document on demand. UpdateConfig checks the revision and field constraints before forwarding a write. See the [form contract](../../plugin-forms.md).

## Purpose
Provide the M7 Wails executable entry point, own the composed backend lifecycle, and expose three bounded diagnostic/configuration modules to Wails.
## Responsibilities
Host Wails options and generated frontend assets; resolve Windows product paths; attach the persisted settings store; construct at most one concrete `internal/application.Application` from explicit normalized configuration; start it before publishing running state; retain any constructed backend for shutdown; close it through Wails shutdown; and bind only Runtime, Plugins, and Settings APIs with module-local latest-only events.
## Non-responsibilities
Backend algorithms, plugin/device protocols, avatar planning, OSC output, and configuration semantics belong to internal packages; root must not duplicate their ownership or invent backend defaults.
## Current implementation
`NewApp` constructs only passive dependencies, API objects, and snapshot stores. Wails `OnStartup` admits one operation, starts event forwarders before settings load so diagnostics remain observable, rejects unsupported platforms into diagnostic mode, loads or creates settings, maps them to an explicit Application config, calls the production `application.NewApp` path once, atomically retains the concrete backend plus its operations seam, and calls `Start` only while startup remains active. Runtime and plugin consumers attach only after successful Start. Every startup failure remains queryable as a sanitized diagnostic, and a constructed failed backend is retained for Close.

`OnShutdown` atomically closes admission and cancels the process context, joins any admitted startup without holding the root lock, stops Plugins/Settings admission, joins consumers and event forwarders, and closes the retained backend at most once using a fixed timeout derived from `context.Background()`. Concurrent shutdown callers share the recorded result, and `closed` is not published until admitted startup ownership has been delivered or exited. `main.go` registers both callbacks and binds exactly `app.runtime`, `app.plugins`, and `app.settings`; the root App itself and template `Greet` are not bound.
The Wails window opens at 1200×768 so the overview starts in its two-column layout; its minimum remains 640×480. The runtime DTO exposes a bounded, owned `planParameters` list with parameter names and driven flags, identified by the current plan generation. The plugin DTO exposes `installedAt` and optional `lastEnabledAt` UTC timestamps, the latest bounded device status from the plugin Host, and optional validated bilingual troubleshooting steps from the manifest. These additions preserve the existing three-API Wails bind allowlist and exclude frame values, source IDs, and plugin-private data.
`SettingsAPI` also exposes a Processing-only snapshot, validation and save path. The save applies a validated replacement pipeline after durable persistence. Preview start, update and stop methods register bounded channel consumers and emit `vrcft:v1:processing-sample` events with canonical channel IDs, validity flags, and input, draft, and applied values. The existing Settings API remains the Wails binding, so the bind allowlist stays at three APIs.

## Public/internal interfaces
The Wails-visible surface is `RuntimeAPI.GetStatus/GetDiagnostics/ReportFrontendError`, `PluginsAPI.List/CheckDevice/CheckIntegrity/GetConfig/SetEnabled/SetNativeAccess/SetRestrictedAccess/UpdateConfig/ListRepository/PreviewRelease/DiscardPackage/PreviewPackage/InstallPackage/UpdatePackage/UninstallPackage`, and `SettingsAPI.Get/Validate/Save`, with versioned `vrcft:v1:runtime-status`, `vrcft:v1:plugins-changed`, and `vrcft:v1:settings-changed` events. The independently queried diagnostic snapshot exposes bounded redacted operational records and retains the startup failure with its stage, time and correlation ID. Frontend reporting accepts four allowlisted stages and at most ten records per minute. `main`, `App`, lifecycle callbacks, API attach/detach/consumer methods, stores, backend seams, and converters remain unbound implementation details.

`CheckIntegrity` takes the displayed plugin ID and review token. Only allowlisted result codes reach the UI. Snapshots expose crash suspension and any failure to persist it.

ListRepository keeps download paths and expected hashes in the host. PreviewRelease consumes a session-bound listing token and returns the regular package review. DiscardPackage drops the matching pending selection. Cleanup applies only to host downloads. See [plugin repositories](../../plugin-repositories.md).

CheckDevice accepts only the bundled Steam Link and PICO Connect identities. It returns a validated listen port and coarse PICO prerequisite states without starting code or returning vendor configuration.

PreviewPackage uses the native picker and keeps the selected path in the host. A new selection invalidates the previous one. InstallPackage requires the current single-use review identifier and revalidates the content digest. UninstallPackage checks the instance displayed on the card.

For local replacements, PreviewPackage also reports installed capabilities, mode, port, publisher, version and enabled state. UpdatePackage consumes a replacement review and an explicit trial mode. The host retains the old installation token and candidate digest. Identical content and reserved IDs cannot be replaced.
## Owned data
Process-wide Wails options, generated frontend assets, injected platform/store/backend/clock/emitter dependencies, the admitted startup operation and process cancellation, zero or one concrete Application, its operations seam, three immutable module stores, event forwarders, and stable shutdown result.
## Dependencies
Depends on `internal/userconfig` for paths and durable settings, `internal/application` for the composed backend and status/operations, existing plugin/API DTO contracts for conversion, Wails runtime events, and generated frontend assets. Product semantics remain owned below root.
## Concurrency and lifecycle
Startup and shutdown are one linearized lifecycle. Shutdown can mark closing and cancel a context-aware admitted boundary while a synchronous backend factory runs outside the root mutex, then joins that operation before reading delivered ownership and closing. A factory has no context by contract and must be synchronously bounded; it is never called under the root lock. API command admission and Settings saves are context-aware, close rejects new work promptly, and close joins admitted work and subscriptions before final publication. All event and backend subscriptions are bounded/latest-only and are canceled and joined before backend Close. The plugin event bridge emits its initial snapshot and non-telemetry changes immediately, while changes limited to frame rate and last-frame time coalesce into at most one latest-value Wails broadcast per second; Runtime and Settings events remain immediate.
## Error handling
Unsupported platform, invalid/missing environment, settings load/validation/conflict, Application construction/Start, command deadline, unknown plugin, revision conflict, and Close failures map to stable bounded Problems. Plugin caller IDs are valid UTF-8 ASCII `a-z0-9` segments separated by one `.`, `_`, or `-`, and are at most 256 bytes; invalid IDs are rejected before keyed command admission, backend calls, or response echo. Expected failures enter diagnostic mode rather than terminating Wails. Full internal errors remain below the binding; repeated shutdown observes one sanitized recorded outcome.
## Performance constraints
The bootstrap must not perform frame processing. High-frequency frame-rate telemetry may update the owned plugin store, but telemetry-only changes cannot produce more than one `plugins-changed` broadcast per second; lifecycle, configuration, and problem changes bypass that limit.

Root owns a slog handler with 200 recent records and a bounded asynchronous disk queue. Startup creates an `application-YYYYMMDDTHHMMSSZ-XXXXXXXX.jsonl` file in `%APPDATA%/vrcft-go/logs`, with a UTC second and an eight-digit hexadecimal collision ID; each run rotates through five files at 5 MiB per file, and the latest 30 runs are retained, including files with the previous long naming format. Disk failures preserve memory diagnostics and report the failure; queue overflow reports omitted disk records. Shutdown joins disk output after consumers stop. Frame payloads are never logged.
## Security boundaries
The closed Bind literal contains exactly the three API fields and no root App. DTO conversion allowlists fields, deep-copies slices/JSON, zeros non-finite rates, requires an allowlisted plugin lifecycle state and JSON-encodable timestamps, and uses valid UTF-8 byte limits: plugin ID 256, name 256, description 4096, version 256, last error 512, JSON configuration 64 KiB, and sorted plugin lists 1024 entries. A fixed-capacity selection heap applies the list cap before copying backend snapshots, bounding Wails snapshot/event memory while comfortably exceeding ordinary local plugin inventories; overflow is deterministically omitted after sorting and produces a module validation Problem. Malformed descriptor snapshots are likewise omitted rather than truncated, so IDs are never changed. Capabilities are a fixed allowlisted set. Tracking frames, internal Application configuration, credentials/tokens, process/session identifiers, plugin executable/root paths, raw logs/errors, mutable backend objects, and stores never cross Wails. The sole permitted configuration document is the bounded owned non-credential JSON returned by `PluginsAPI.GetConfig`.
## Required tests
Diagnostic tests cover persistent JSON, rotation, memory fallback, redaction, concurrent writes/close, ingress bounds, startup error correlation and null-free plugin failure arrays across JSON serialization. These diagnostic records intentionally extend the older generic Problem boundary: messages are redacted before persistence and display. The application log destination is exposed so users can locate local files; configuration documents and unredacted internal objects remain excluded.

Root normal/race tests cover passive construction, startup diagnostics, one-time construction, ownership delivery, settings and factory boundaries, Start failure, consumer attachment, shutdown-before/during/after startup, cancellation, background timeout, at-most-once Close, module admission, snapshot ownership, bounded sanitization, semantic event coalescing, public plugin exact-limit/+1/invalid-UTF-8 cases, overflow aggregation/revision stability, and post-close suppression. `backend-lifecycle-owned` proves the production NewApp path, concrete field ownership, and Start/Close calls; `wails-lifecycle-callbacks` proves real callback registration; `wails-bind-allowlist` proves the exact three bindings with no App; and `TestM7BackendPrerequisiteInterfacesEndToEnd` exercises first-run persistence, all three module events, immediate plugin mutations, restart-required settings save, and idempotent shutdown together.
## Known gaps
The archived project-status generator and historical reports remain available for a future large development cycle. Routine work does not refresh them.
## Completion definition
The root constructs one explicitly configured Application, starts it before presenting the UI, closes it reliably through Wails lifecycle callbacks, and exposes only the approved M7 frontend surface.
