# Project Specifications

This directory is the map of package ownership, subsystem boundaries, and executable checks for VRCFaceTracking-Go during daily development.

The product has a control path and a frame path. The control path turns VRChat avatar changes and local avatar configuration into compiled OSC bindings and required parameters. The active Avatar plan and live Processing consumers together determine plugin subscriptions. The frame path carries subscribed tracking data through ingest, merge, processing, evaluation, and OSC output when an Avatar plan is ready; Processing previews can also consume data without an Avatar.

- [Project completion archive](archive/2026-12-09-project-completion/README.md) preserves the completed M0–M7 plan and the last generated report. These files are historical evidence, not a current work queue.
- [Issue tracker](issues.md) tracks development findings and community reports, with manual entry templates and monthly archives.
- `packages/` specifies every Go package returned by `go list ./...`.
- `subsystems/` specifies frontend, parameter definitions, release, and end-to-end behavior.

The `projectstatus` generator remains available for a future major development cycle. Do not generate or check project status during routine development. Run checks from the relevant package or subsystem specification, and track new work in the [issue tracker](issues.md).
