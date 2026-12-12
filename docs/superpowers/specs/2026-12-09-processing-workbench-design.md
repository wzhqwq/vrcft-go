# Processing Workbench Design

**Date:** 2026-12-09
**Status:** Approved on 2026-12-11

## Intent

Make processing usable during normal operation: edit several related tracking channels together, see the effect of unsaved changes on live input, save processing without restarting the app, and inspect all current channel data in a useful spatial layout.

## Approaches

- **Chosen: separate processing draft and save operation.** Processing has its own revision-aware draft and saves only the processing portion of settings. A separate preview pipeline evaluates the draft; the active pipeline changes only after a successful save. This adds a backend API and preview lifecycle but keeps other settings drafts isolated.
- **Considered: reuse the whole-settings draft and save.** This would reuse more frontend code but could silently save unrelated OSC, avatar, or plugin-root edits when the user saves Processing.
- **Considered: show only the active processing configuration.** This would need less preview machinery but would not show the effect of unsaved tuning, which the user explicitly requested.

## Scope and boundaries

- Add **Processing** to the top navigation beside Overview, Plugins, Settings, and Diagnostics. Remove processing forms from Settings. Processing has internal **Data processing**, **Mutual exclusion groups**, and **Data overview** tabs, all sharing one draft. Switching between these internal tabs preserves edits without a dialog.
- Keep the other Settings fields and their existing restart rules. A Processing save only changes Processing, with its own conflict detection and error display.
- Keep existing processing semantics, channel IDs, stored settings format, and OSC output behavior except for applying saved Processing changes at runtime.
- Introduce consumers as the reason to request tracking data and run processing. An absent or unusable Avatar plan removes the OSC consumer but does not disable an active preview or overview consumer.
- Support English and Simplified Chinese, keyboard use, screen readers, and the existing 640×480 minimum window without page-level horizontal overflow.
- Do not turn this feature into a general frame logger or persist preview samples.

## Processing edit and save behavior

- The Processing page loads a processing-only saved snapshot and clones it into an independent draft. A dirty state is computed against that saved snapshot. Changes in the Settings page never enter this draft; Processing saves never submit Settings page edits.
- The page has an explicit **Save and apply** action and a visible state label: **Preview uses unsaved changes; actual output still uses the last saved settings** while dirty. Successful save replaces the saved snapshot and applies the config to the running processing pipeline before reporting success. It does not claim a restart is needed for Processing.
- When leaving Processing for another top-level page with a dirty draft, show **Save and leave**, **Discard and leave**, and **Continue editing**. Save and leave navigates only after a successful save and runtime apply; validation, conflict, or apply failure leaves the user on Processing with the draft intact. Discard restores the saved Processing snapshot.
- Concurrent writes must not overwrite another settings writer. The backend checks whether Processing changed since the draft was loaded, merges only the validated Processing field into the latest settings document, and persists atomically. Changes to unrelated Settings fields do not force a Processing conflict. Build the replacement pipeline before persistence; its serialized swap after persistence must be infallible. Any failure before persistence keeps the active pipeline unchanged.
- The frontend validates basic numeric and collection shape while editing; the backend performs canonical validation. Invalid drafts cannot be saved or used to calculate a new preview. Keep the last numeric values visibly marked stale or clear them, with an explicit invalid-draft message.

## Consumer-driven data path and hot update

- The coordinator owns a registry of consumers. Each consumer description includes its required **set of processing channel IDs**, delivery type, and lifecycle token. The OSC consumer derives its channels from the active Avatar plan; the selected-channel preview requests its chosen channel (and the other axis when it is an X/Y graph); the Data overview requests the channels it displays. The descriptor may also request non-scalar activity state such as Lip activity, which the existing OSC plan needs and which is not one of the 85 processing channels.
- The coordinator computes the union of all active consumers' needs, converts it to the existing eye/expression/lip plugin subscription masks, and reconciles enabled compatible plugins. Consumer changes alter the union without discarding unrelated consumers. With no consumers, stop data processing and release unnecessary plugin subscriptions; a disabled plugin remains disabled even if a consumer wants its channels.
- Move tracking generation and plugin subscription ownership from Avatar-plan installation to consumer reconciliation. A nonzero tracking generation exists while a preview or overview consumer is active, even without a usable Avatar plan. Increment the tracking generation when source subscriptions change so old frames cannot enter a new subscription. The Avatar plan retains its own generation for OSC catalog and publication; the coordinator checks the frame against the current tracking generation and publishes only through the current usable Avatar plan. A plan replacement cannot publish a frame accepted under the previous plan.
- The coordinator runs the active processing pipeline for each merged frame or tick **when at least one consumer exists**, regardless of Avatar readiness. It distributes bounded snapshots to matching consumers by their requested channel sets. Removing the last consumer stops processing; adding one resumes with clean state and a fresh generation. A slow UI consumer never blocks OSC publication or the coordinator.
- The coordinator serializes the active pipeline with config replacement. Build and validate the replacement before switching. On success, swap it atomically at a frame boundary; reset processing filter/dropout history for the new configuration and make the reset visible as a short preview discontinuity, not a false smooth continuation.
- The preview service observes the **merged frame entering the active processing pipeline** and the corresponding **active processed frame**. It evaluates the unsaved draft in a separate stateful pipeline with the same frame timestamps and generation. This makes the selected-channel comparison reflect actual host input and the proposed settings, including merge selection, filtering, dropout, and mutual exclusion. Observing an individual plugin before merge would not faithfully represent actual output.
- A selected-channel preview is explicitly switched on or off by the user and defaults off. When on, it shows large numeric **Input**, **Draft result**, and **Currently applied result** values plus a shared-axis visual. The active result makes the pending save distinction explicit. A multi-channel edit lets the user choose one of its selected channels for this preview; selection changes do not alter the draft.
- The Data overview subscribes only while visible and shows currently applied channel values. A visible status distinguishes live, unavailable, and stale input. A closed preview or hidden overview releases its consumer. Samples are bounded and rate-limited for UI rendering; the frame/OSC path must not wait for the UI or allocate unbounded queues. Without a usable Avatar plan, the page still shows plugin-derived data and labels OSC output as unavailable.
- The backend owns a typed, versioned Processing API and bounded preview events. The frontend reaches it through a typed Wails port and an independent Processing module. Events carry channel IDs, finite numeric values, validity, timestamp, generation, and configuration revision; they do not expose plugin-private payloads or raw diagnostic identifiers. Reject out-of-order revisions and stop event delivery on unmount.
- Debounce draft preview configuration updates so slider drags do not compile a pipeline on every input event. Restart the preview pipeline when its draft configuration changes and label the short filter warm-up period. Preview failure cannot block OSC output.

## Controls and channel selection

- Present the valid range or relationship beside every numeric control. Use a slider with a linked numeric field for naturally bounded values such as deadzone (`0 ≤ value < 1`) and EMA alpha (`0 < value ≤ 1`). Use a numeric field with clear validation for positive but unbounded values, time durations, calibration endpoints, and clamp endpoints. Do not invent a false finite limit merely to draw a slider. Units are shown for milliseconds and pupil diameter.
- Keep a default profile and per-channel overrides. The edit view supports selecting multiple channels and applying one profile to them in a single action. The stored format remains one override per channel; bulk editing writes identical values into the selected overrides. Existing differing values are never silently overwritten: show a mixed-values state and an explicit apply action. Clearing an override returns that channel to the default profile.
- Refine the channel catalog into semantic groups with one-click selection for a whole group, a Left/Right pair, or an X/Y pair. Search and grouping work together. A channel may have both a processing override and mutual exclusion membership. Mutual exclusion editing prevents a channel from belonging to two exclusion groups and explains unavailable choices. The same picker is reused for bulk processing and mutual exclusion editing.
- Numeric editing is keyboard-accessible, has visible focus and exact-value entry, and does not submit an invalid number while the user is midway through typing.

## Data overview layout

- Render each X/Y pair as one two-dimensional plot with labeled X and Y axes and a numeric coordinate readout; do not split the pair into two independent bars.
- Put Left and Right channels in matching columns, aligned by semantic family (gaze, openness and pupil; eye and brow expressions; cheeks; mouth and lip; neck). Put channels without a side in a bottom full-width section. Related scalar channels sit together within each family.
- Use known channel semantics for the plot scale and labels. Where the input contract has no finite display range, use a clearly labeled adaptive display window while retaining the exact numeric value; clipping must be visible rather than silently hiding out-of-range input.
- At 640×480, the columns stack in Left, Right, then unpaired order. The page scrolls vertically; plots remain legible and do not force horizontal scrolling.
- The visual reference is VRChat's [OSC Debugging](https://docs.vrchat.com/docs/osc-debugging) display of incoming addresses, values, and ranges. This UI uses larger numbers and graph types suited to scalar and X/Y tracking channels.

## Verification

- Go tests cover processing-only persistence and revision conflicts, hot swap at a frame boundary, filter-state reset, preview isolation from actual output, consumer union and removal, preview-only operation without an Avatar, plugin enabled preference, generation changes, Lip activity, invalid drafts, slow/unsubscribed consumers, and bounded sample delivery.
- Frontend tests cover independent drafts, bulk selection and mixed values, slider/value synchronization and range errors, live preview toggle and selected channel, dirty navigation choices and failed-save retention, and stale/unavailable states.
- Browser tests cover the 640×480 layout and left/right/XY overview arrangement with deterministic mock frames. Run the relevant Go package tests and frontend check, test, and build gates before completion.

## Assumptions to confirm

- “Other tab” means another **top-level** navigation page. The three internal Processing tabs share a draft, so changing among them does not ask to save.
- Data overview shows **currently applied** processed output; the Data processing preview is the place to compare input, unsaved draft, and active output.
