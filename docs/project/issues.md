# Issue Tracker

Manually track issues discovered during development and reported by the open-source community, including progress, verification results, and archive history. Acceptance requirements remain defined by designs, plans, and package/subsystem specifications.

## Quick Entry

1. Search this file, including archived entries, for matching keywords or community links before adding an issue.
2. Copy the template below into the appropriate active section. Use `DEV-0001` for development findings and `COM-0001` for community issues. Increment each sequence independently, keep IDs unique across active and archived entries, and never reuse an ID.
3. Fill in the ID, title, discovery date, and description to record an issue. Other fields can keep their defaults. Use `YYYY-MM-DD` for dates.
4. As work progresses, update the status, updated date, and next action. When work ends, record the end date, resolution or closure reason, and verification evidence.

Classify the source by where the issue was first discovered. If a development finding is later reported to the community, add the link to the existing entry without changing its ID. Add duplicate reports to the same entry. Community issues include user reports for this project and issues in upstream or dependency projects that affect this project. Record the project and original issue link, or the reporting channel if no link is available.

## Status Conventions

| Status | Meaning and required updates |
| --- | --- |
| `unconfirmed` | Newly recorded; reproduction or impact assessment is pending. |
| `open` | Confirmed; work has not started. |
| `in_progress` | A fix or follow-up is underway; record the next action. |
| `blocked` | Progress cannot continue; record the blocker, dependency, and next review date. |
| `pending_verification` | A fix has been submitted or an upstream solution is available; verification in this project is pending. |
| `resolved` | Verified as fixed in this project; record the version or commit and verification results. |
| `closed` | No further work is planned; record the reason, such as duplicate (with the original ID), not applicable, or a decision not to fix. |

The usual flow is `unconfirmed` -> `open` -> `in_progress` -> `pending_verification` -> `resolved`. Use `blocked` or `closed` as appropriate. Failed verification returns an issue to `in_progress`. Closure of a community issue does not establish resolution in this project; check the dependency version, integration, and verification results.

Archiving changes an entry's location, not its status. If an issue recurs, move the original entry back to its active section, preserve its ID and history, set it to `unconfirmed` or `open`, and record the reopening date and reason.

## Manual Entry Template

Copy the entire entry and replace the angle-bracket placeholders. Use `COM` instead of `DEV` for community issues. For complex issues, append reproduction steps, logs, or checklists directly to the entry; no separate index table is required.

```markdown
### DEV-<four-digit number> · <Issue title>

- Status: unconfirmed
- Discovered: <YYYY-MM-DD>
- Updated: Not yet updated
- Owner: Unassigned
- Affected scope: Not yet assessed
- Source/links: Not yet recorded (code location, community project and issue URL, related IDs or PRs)
- Description: <Observed behavior; include reproduction steps and expected versus actual behavior when known>
- Next action: Confirm the issue and assess its impact
- End date: —
- Resolution/closure reason: —
- Verification evidence: — (check commands and results, version/commit, or manual verification records)
- History:
  - <YYYY-MM-DD>: Recorded.
```

## Active Issues: Development Findings

### DEV-0001 · Notify user about setting fallback avatar configuration file when unrecognized avatar is used

- Status: resolved
- Discovered: 2026-09-12
- Updated: 2026-09-13
- Owner: wzhqwq
- Affected scope: frontend - overview - avatar plan
- Source/links: `frontend/src/pages/OverviewPage.svelte`, `frontend/src/pages/OverviewPage.test.ts`
- Description: When the user uses an unrecognized avatar (especially for local testing avatar, which has a prefix "local:sdk_"), the system should notify the user about setting the fallback avatar configuration file to make parameter binding work correctly. This will help users understand how to manage their avatar settings and ensure a better user experience.
- Next action: None.
- End date: 2026-09-13
- Resolution/closure reason: Overview now shows a fallback configuration prompt when an avatar has a failed plan with no resolved configuration path.
- Verification evidence: `pnpm.cmd exec vitest run src/pages/OverviewPage.test.ts -t "prompts for a fallback configuration"` passed.
- History:
  - 2026-09-12: Recorded.
  - 2026-09-13: Added and verified the Overview notification.

### DEV-0002 · Set OSC output to stopped when the active OSC server refused our connection

- Status: resolved
- Discovered: 2026-09-12
- Updated: 2026-09-13
- Owner: wzhqwq
- Affected scope: osc - OSCStatus
- Source/links: `frontend/src/lib/modules/runtime/map.ts`, `frontend/src/lib/modules/runtime/runtime.test.ts`
- Description: When the active OSC server refuses our connection, the system should set the OSC output to stopped, instead of showing the connection error, which may confuse users. This will help users understand the current state of the OSC output and avoid confusion.
- Next action: None.
- End date: 2026-09-13
- Resolution/closure reason: OSC discovery failures with no active connection or target now map to stopped and omit the low-level connection error; connected output failures remain errors.
- Verification evidence: `pnpm.cmd exec vitest run src/lib/modules/runtime/runtime.test.ts -t "maps bounded OSC status"` passed.
- History:
  - 2026-09-12: Recorded.
  - 2026-09-13: Added and verified stopped-state mapping for refused discovery connections.

### DEV-0003 · Support UTF-8 with BOM encoding when loading avatar configuration

- Status: resolved
- Discovered: 2026-09-12
- Updated: 2026-09-13
- Owner: wzhqwq
- Affected scope: avatar - readConfig
- Source/links: `internal/avatar/config.go`, `internal/avatar/config_test.go`
- Description: The system should support UTF-8 with BOM encoding when loading avatar configuration files. VRChat generates avatar configuration files with UTF-8 with BOM encoding, which may cause issues when loading these files. By supporting this encoding, the system can ensure compatibility with VRChat and other applications that use this encoding.
- Next action: None.
- End date: 2026-09-13
- Resolution/closure reason: The bounded decoder now removes one standard UTF-8 BOM at the beginning of a configuration file before JSON decoding.
- Verification evidence: `go test ./internal/avatar -run 'TestReadConfig(AcceptsUTF8BOM|DecodesInputEndpoints|EnforcesBounds)' -count=1` passed.
- History:
  - 2026-09-12: Recorded.
  - 2026-09-13: Added and verified UTF-8 BOM decoding support.

### DEV-0004 · Discover the active VRChat avatar when the application starts

- Status: resolved
- Discovered: 2026-09-28
- Updated: 2026-09-28
- Owner: Codex
- Affected scope: application - avatar plan installation - plugin activation
- Source/links: `internal/osc/controller.go`, `internal/osc/controller_test.go`, `internal/osc/mdns.go`, `internal/avatar/discovery.go`, `scripts/diagnose-avatar-oscquery.ps1`, `scripts/diagnose-controller-avatar.go`; Pico 4 Pro manual validation; [VRChat OSCQuery documentation](https://docs.vrchat.com/docs/oscquery), [upstream VRCFaceTracking OSCQuery avatar parser](https://github.com/benaclejames/VRCFaceTracking/blob/master/VRCFaceTracking.Core/OSC/Query/OscQueryAvatarInfo.cs)
- Description: When the application starts after VRChat already has an avatar active, it does not know that avatar until VRChat sends a later `/avatar/change` message. A managed tracking plugin can therefore be enabled with its lifecycle running while remaining inactive at 0 FPS. Switching avatars sends the notification and activates the matching subscription. Startup should acquire the current avatar and install its plan without requiring a manual avatar switch.
- Next action: None.
- End date: 2026-09-28
- Resolution/closure reason: Startup OSCQuery discovery now reads the active avatar from VRChat's `/avatar` subtree and publishes it to the application; local SDK IDs can use the configured fallback plan. Real-device validation confirmed the issue is fixed.
- Verification evidence: Manual Pico 4 Pro validation originally reproduced the inactive 0 FPS state. Live `scripts/diagnose-avatar-oscquery.ps1` queried VRChat and obtained `local:sdk_V3_0_sleeve_test`; `go run ./scripts/diagnose-controller-avatar.go` then published that ID on the real Controller mailbox without an avatar switch. `go test ./... -count=1`, `go test -race ./internal/avatar ./internal/osc ./internal/application ./internal/plugins -count=1`, and `go vet ./internal/avatar ./internal/osc ./internal/application ./internal/plugins` passed. User subsequently confirmed the issue is fixed in a real-device run.
- History:
  - 2026-09-28: Recorded after successful Steam Link hardware validation identified the missing startup avatar notification.
  - 2026-09-28: Added OSCQuery `/avatar` startup discovery and controller regression coverage; awaiting live VRChat validation.
  - 2026-09-28: Live diagnostics found a subroot lookup error, a shared mDNS browse-channel panic on shutdown, and rejection of VRChat's `local:sdk_` ID. Corrected all three; real Controller now publishes the startup ID. Full desktop plan activation awaits fallback configuration and retest.
  - 2026-09-28: User confirmed the startup avatar issue is fixed in a real-device run; marked resolved.

### DEV-0005 · Suppress the console window for managed plugins on Windows

- Status: resolved
- Discovered: 2026-09-28
- Updated: 2026-09-28
- Owner: Codex
- Affected scope: plugins - Windows process launcher
- Source/links: `internal/plugins/process_windows.go`, `internal/plugins/process_windows_test.go`, `build/build-steamlink.ps1`; Pico 4 Pro manual validation
- Description: Starting the Steam Link plugin from the desktop application opens a Command Prompt window. The plugin is built as a console executable, and the Windows process launcher does not currently set process creation flags that suppress the child console window. Managed background plugins should start without opening a separate console window.
- Next action: None.
- End date: 2026-09-28
- Resolution/closure reason: The Windows launcher hides the managed plugin console; desktop validation confirmed no Command Prompt window appears.
- Verification evidence: User confirmed on Windows that the managed Steam Link plugin no longer opens a console window. `TestConfigureProcessSuppressesManagedPluginConsole`, `go test ./... -count=1`, and `go test -race ./internal/osc ./internal/application ./internal/plugins -count=1` passed; plugin tests cover real-process IPC and supervisor paths.
- History:
  - 2026-09-28: Recorded from the Steam Link hardware validation session.
  - 2026-09-28: Set the Windows child process to hide its console and verified launcher configuration and plugin package tests; awaiting visual desktop validation.
  - 2026-09-28: User confirmed the console window no longer appears; marked resolved.

### DEV-0006 · Validate and map additional Steam Link telemetry

- Status: open
- Discovered: 2026-09-28
- Updated: 2026-09-28
- Owner: Unassigned
- Affected scope: steamlink - OSC input profile and validity mapping
- Source/links: `internal/steamlink/input.go`, `internal/steamlink/mapping.go`; Pico 4 Pro OSC capture
- Description: Live Steam Link telemetry includes fields outside the validated adapter profile. Deferred fields include `EyesLook*` and `/tracking/eye/*`, which overlap the supported combined gaze source; `/sl/xrfb/facec/UpperFace` and `LowerFace`, whose relationship to tracking validity or loss is not yet established; and additional tongue and soft-palate directions without validated canonical conversions. `/avatar/parameters/*` messages are VRChat parameter traffic and are intentionally ignored to prevent output feedback. Guessing mappings could duplicate eye motion or publish invalid tracking data.
- Next action: Capture controlled calibration and tracking-loss samples, compare overlapping eye signals, and define canonical mappings only where the observed semantics and ranges are repeatable.
- End date: —
- Resolution/closure reason: —
- Verification evidence: A live loopback capture decoded 20 datagrams without errors and reported the listed addresses as unknown while recognized gaze and face weights continued to produce frames.
- History:
  - 2026-09-28: Recorded the telemetry deliberately deferred after the first Pico 4 Pro capture; the observed `ToungeOut` spelling is handled separately as a direct alias.

### DEV-0007 · Automatic eye routing retains an expired source during a device switch

- Status: open
- Discovered: 2026-12-15
- Updated: 2026-12-15
- Owner: Unassigned
- Affected scope: Automatic tracking source selection and plugin device availability
- Source/links: `internal/tracking/routing.go`, `internal/application/coordinator.go`, `docs/project/packages/internal-tracking.md`
- Description: With both plugins enabled in one generation, let PICO Connect publish valid eyes, then let its eye fields expire while the plugin remains active. Submit valid Steam Link eyes. Automatic selection retains PICO Connect because it still advertises the eye capability. The alternate input does not reach the avatar. The current tracking contract explicitly bases availability on capability.
- Next action: Test a live handoff with both plugins enabled. Determine how device disconnects should affect automatic routing while preserving manual selection and tolerance for brief gaps.
- End date: —
- Resolution/closure reason: —
- Verification evidence: A temporary two-source replay retained an empty PICO eye mask. Processing held the previous 0.75 through 600 ms after the last valid sample and decayed to zero by 900 ms. Removing PICO selected the cached Steam Link value of 0.525.
- History:
  - 2026-12-15: Reproduced the handoff behavior independently of the sustained partial-closure report in COM-0001.

## Active Issues: Open-Source Community

### COM-0001 · PICO Connect eyelid output stays near ordinary open during partial closure

- Status: unconfirmed
- Discovered: 2026-12-15
- Updated: 2026-12-16
- Owner: Unassigned
- Affected scope: PICO Connect protocol 2, left and right eyelid mapping
- Source/links: Direct headset test report, `internal/picoconnect/mapping.go`
- Description: The user reported that partial closure producing roughly 0.50–0.75 on Steam Link stays near 0.75 on PICO Connect. Matching the ordinary-open scale alone did not restore this range.
- Next action: If the plateau recurs, check the selected eye source and recent device switches before restarting. Compare live Blink and processed openness with the avatar's outgoing eyelid values in the same session.
- End date: —
- Resolution/closure reason: —
- Verification evidence: A temporary loopback check confirmed that full closure changes Blink on both sides. Replaying equivalent protocol 2 and Steam Link inputs through decoding, IPC framing, merge, EMA (0.6), evaluation and UDP OSC produced identical left and right Float outputs across adapters. The synthetic steps from 0.75 to 0.50 settled within 0.001 of their targets. This checks the current code with reconstructed inputs, without observing a live avatar session.
- History:
  - 2026-12-15: Recorded the plateau after the previous range adjustment.
  - 2026-12-15: Compared two degrees of squint and replayed 250 ms summaries through both adapters. The reported sustained plateau remains unconfirmed. Tracked the distinct source handoff behavior in DEV-0007.
  - 2026-12-15: Tested live protocol 2 input with only the local PICO plugin, the application backend and two temporary Float bindings. Squint rose before Blink during partial closure. The OSC receiver observed intermediate eyelid values during the hold. Each received value matched a publication in the preceding 100 ms. This run did not exercise VRChat or the user's avatar.
  - 2026-12-16: The user opened the desktop app and reported that eyelid values no longer stayed at 0.75 during a manual retest. The mapping was unchanged during the investigation. The original trigger remains unknown.

## Periodic Review and Archiving

- Review this file during its first maintenance update each month, and review active issues before a release. Maintainers perform this process manually; archiving is not automatic.
- Review each active entry's status and next action, and record community updates. Blocked issues should have a specific next review date. Keep unresolved issues active regardless of inactivity.
- Move complete `resolved` and `closed` entries whose end dates precede the first day of the current month into the archive below. Group them by the month of archiving, for example `### 2026-10`. Change entry headings to level four, such as `#### DEV-0001 · Title`, and preserve every field and history item.
- Remove the original active entries after moving them to avoid duplicates. Preserve IDs, sources, end dates, and resolution or closure evidence. Resolved issues require verification evidence; closed issues require a closure reason. Complete any missing information before archiving.
- Update the last review date below after each review, even if no entries qualify for archiving. If the archive becomes large, move monthly groups to `issues-archive/YYYY-MM.md` and retain relative links here. Reopening still moves the original entry back to its active section.

Last reviewed: Not yet reviewed.

## Archive

No archived entries yet. Add a monthly group here when archiving for the first time.
