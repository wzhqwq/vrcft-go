---
id: frontend
kind: frontend
path: frontend
milestone: M7
depends_on: [internal-application]
checks:
  - id: type-check
    description: Svelte and TypeScript checks pass
    type: command
    command: frontend-test
    weight: 3
    required: true
  - id: production-build
    description: Frontend production build passes
    type: command
    command: frontend-build
    weight: 2
    required: true
  - id: runtime-diagnostics-view
    description: UI exposes module status and bounded runtime diagnostics
    type: symbol
    path: frontend/src/pages/DiagnosticsPage.svelte
    pattern: 'refreshDiagnostics'
    weight: 2
    required: true
---
# Subsystem: frontend

Plugin cards distinguish repeated failure from a failure to save the pause. Manual file checks report bounded results for the reviewed installation without exposing local paths or granting access. A directory comparison alone cannot establish publisher identity.

In safe mode Overview and Plugins explain the paused session. Hide setup, installation, enablement and grant actions. Keep disabling, revocation and removal available. Pending cleanup is a problem state with a retry action.

Plugin repository browsing starts only on explicit request. Search uses the loaded index. Download opens the shared install or replacement review. Dismissal releases a pending download. See [plugin repositories](../../plugin-repositories.md).

Plugin cards with a form open a bilingual editor on demand. The draft uses typed controls, displays limits, restores defaults locally and saves against the loaded revision. A revision conflict preserves edits until reload or dismissal. See the [form contract](../../plugin-forms.md).

Overview offers Device setup for the bundled Steam Link and PICO Connect drivers. Prompt once when no plugin shows prior configuration, authorization or enablement. Selection only requests read-only hints. Granting native access requires a separate action. The input test owns a temporary Processing subscription, including cleanup when startup resolves after dismissal. Count only fresh frames from the selected plugin and show Avatar and OSC separately.

The Overview and Plugins pages show plugin process lifecycle and device availability separately. An enabled running plugin whose device reports `error` or `disconnected` counts as a problem, is sorted ahead of healthy plugins, and shows its bounded device message or a generic no-data hint. Disabled plugins do not show stale device warnings.

If the plugin manifest contains paired English and Chinese troubleshooting steps, both device warnings offer a help button. The shared dialog renders plugin text as plain text in the current UI language, updates when the language changes, and returns keyboard focus to its trigger on close. Plugins without a guide show no help button.

## Purpose
Provide the accessible desktop control center for runtime status, plugin operations, restart-required settings, and safe diagnostics.
## Responsibilities
Own the Overview, Plugins, Processing, Settings, and Diagnostics pages; present bounded Runtime, Plugins, Processing, and Settings module state; collect independent typed drafts; and render safe runtime, avatar-plan, OSC, plugin, and operational diagnostic information.
## Non-responsibilities
Business rules, hardware and network access, filesystem and process access, avatar planning, plugin-private configuration editing, and persistence remain in the bound Go services.
## Current implementation
The desktop UI supports Simplified Chinese and English. A separate language preference in Settings can follow the system language or select either language explicitly, persists locally, and applies immediately. Unsupported system languages fall back to English; tracking configuration continues to use its existing restart-required save flow.
`App.svelte` creates and independently starts/disposes Runtime, Plugins, Settings, and Processing modules, owns the active page, and protects dirty Settings and Processing drafts before top-level navigation. `OverviewPage.svelte` presents avatar drive status with plugin input controls and compact OSC status; `PluginsPage.svelte` filters, paginates, and controls plugins; `SettingsPage.svelte` owns restart-required settings; `ProcessingPage.svelte` owns processing-only saves, channel and mutual exclusion editing, live preview, and data overview; and `DiagnosticsPage.svelte` owns recent runtime logs and bounded safe-copy output. Processing uses a searchable semantic channel picker with group, Left/Right, and X/Y selection. Mutual exclusions prevent a channel from belonging to two groups.
The overview now uses a fixed avatar drive panel beside a compact plugin/OSC control column at wide widths, and stacks them at narrow widths. The avatar panel shows supported and currently driven counts from one plan snapshot, with a modal listing only supported parameters and their current input status. It substitutes pending, empty, failed, and stale content in place. The plugin panel selects at most three entries by fault/recovery/working/other priority, then last manual enable or first discovery time, then name and ID. It shows advertised Eye, Expression, and Lip icons, active FPS, a quick power button, and an obvious button to the full plugin page. OSC has only status, target, and a Settings button. One icon-and-text navigation bar remains at the top at every supported width and scrolls within itself when necessary.
Processing now has a top-level page with Data processing, Mutual exclusion, and Data overview tabs. Its independent draft saves only Processing. The selected-channel preview compares live input, unsaved draft output, and currently applied output; the overview groups X/Y data into plots and aligns Left and Right channel families. Leaving the page with unsaved changes asks whether to save, discard, or continue editing. Both views use consumers that release their channel subscriptions when closed or hidden.

## Public/internal interfaces
Pages consume typed module view state and commands. `lib/wails/production.ts` is the direct adapter boundary for generated Wails RuntimeAPI, PluginsAPI, SettingsAPI, and runtime events; the adapters expose typed ports to the modules rather than allowing pages or reusable components to call generated bindings.
## Owned data
Runtime, Plugins, Settings, and Processing own separate view state and disposal lifecycles. Settings owns a cloned draft for restart-required fields; Processing owns an independent draft, save state, and preview samples. Plugins scopes command state to each plugin. Overview selects at most three plugin controls from the Plugins snapshot independently of the plugin list's filter and Runtime control failures.
## Dependencies
Depends on the three versioned Wails APIs backed by `internal/application` and the generated Wails bindings. Dependency flow is pages and `AppShell`, then project UI/layout components and patterns, then typed modules, then `lib/wails` adapters and generated bindings.
## Concurrency and lifecycle
The Runtime, Plugins, Settings, and Processing modules start independently. Processing owns bounded preview streams while visible; the other modules retain their invalidation subscriptions. They reject stale revisions, retain the last valid snapshot after refresh failure, and dispose subscriptions when the application unmounts.
## Error handling
Runtime distinguishes request, parsing, revision and subscription failures. Null legacy plugin-failure arrays normalize to empty arrays. Diagnostics fetches recent logs independently of Runtime status decoding and polls only while the page is mounted. The compact module rows show problem details; retained startup failure and bounded filtered logs can be copied. Displayed and copied error text is redacted, and timestamps use Chinese formatting in the system timezone.

Initial module failures render no-data problem states, while later failures retain and label the last valid state as stale. An OSC discovery connection failure with no active connection or output target is presented as stopped rather than as an active output error; errors after an output connection exists remain visible. Settings surfaces field, validation, conflict, and save outcomes without discarding a dirty draft; plugin failures remain isolated to the affected card; diagnostics exposes bounded sanitized problems and empty or unsupported states.
## Performance constraints
The UI renders bounded status snapshots rather than tracking frames, paginates plugin lists, and keeps module refreshes independent so one event does not trigger a global refresh.
## Security boundaries

The plugin card displays the directory source, ID, version and native access warning before confirmation. Only a separate affirmative command grants native access. An opaque review identifier ties the command to the displayed record. The overview directs unapproved plugins to the full review.

Local ZIP review and permission to run are separate confirmations. The install dialog shows self-reported publisher and content digest. Uninstall is available only on managed local cards. Reuse of retained settings is opt-in. Restricted packages show the requested loopback port and offer restricted access first. Native approval requires a separate action under compatibility options.

A same-ID local ZIP opens a replacement review with the two versions, self-reported publishers, capabilities, modes and requested UDP ports. Highlight publisher changes. A separate mode-specific confirmation permits trial execution even when disabled. Distinguish a failed trial from a committed update with a subscription error.

Only the typed Wails port adapters call generated bindings. Pages and reusable UI/pattern components do not import generated Wails code, and diagnostics excludes credentials, plugin-private JSON, process/session identifiers, executable paths, mutable backend objects, and raw internal errors.
## Required tests
Vitest covers Wails ports and DTO mapping, independent module lifecycle/revision behavior, Settings and Processing draft behavior, reusable UI/layout/pattern accessibility and interaction contracts, and all five pages. Playwright covers deterministic mocked Wails workflows and responsive behavior at the supported floor and desktop viewports. `pnpm` test, browser, Svelte check, and production-build gates provide frontend evidence; Go tests, vet, and the Wails build verify the integration boundary.
## Known gaps
Final source review and the generated-evidence refresh remain separate completion gates. Generated project status stays read-only until the reviewed source is intentionally refreshed through its generator.
## Completion definition
Users can navigate the five pages, inspect runtime and plugin state, make immediate plugin changes, edit and save Processing with live draft preview and immediate application, edit other restart-required settings with dirty-draft protection, and inspect safe runtime diagnostics and module health through independently refreshed modules. The UI remains usable from the `640x480` floor with one persistent top navigation and no page-level horizontal overflow.
