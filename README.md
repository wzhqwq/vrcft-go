# VRCFaceTracking-Go

[简体中文](README.zh-CN.md) | English

VRCFaceTracking-Go is a Windows desktop app that sends face and eye tracking data from local plugins to the active VRChat avatar over OSC. It provides a control panel for plugin input, avatar parameters, tracking adjustments, and diagnostics.

## What it does

- **Tracks the active avatar.** Reads VRChat avatar changes, loads the avatar's local OSC configuration, and sends only the parameters supported by that avatar. A fallback avatar configuration can be selected in Settings.
- **Manages local plugins.** Discover and enable plugins, and inspect their capabilities, activity, frame rate, and errors. The included Steam Link plugin receives eye and expression tracking over local OSC; the PICO Connect plugin receives its legacy binary tracking stream.
- **Tunes tracking output.** Set input calibration, response, smoothing, and signal-loss behavior globally or per channel. Mutual exclusion groups prevent conflicting channels from driving an avatar at the same time.
- **Connects to VRChat OSC.** Discover the OSC output target automatically or set an IP address and port manually.
- **Shows what is happening.** Overview displays avatar drive status, supported and currently driven parameters, plugin input, and OSC output. Diagnostics shows startup failures, module state, and recent redacted logs that can be copied when reporting a problem.
- **Uses your preferred language.** The interface supports English and Simplified Chinese. Choose a language in Settings or follow the system language; unsupported system languages use English.

## Project origins and credits

VRCFaceTracking-Go is an independent Go redevelopment of [VRCFaceTracking](https://github.com/benaclejames/VRCFaceTracking). It is not an official release of, or endorsed by, the VRCFaceTracking project.

The **Steam Link** plugin's OSC field mapping was informed by Valve's documented settings and [LinkFT](https://github.com/ykeara/LinkFT). The adapter implements its own mapping and does not reuse LinkFT source code. See the [Steam Link source notes](plugins/steamlink/README.md#input-evidence-and-limits) for the specific references and limitations.

The **PICO Connect** plugin independently implements protocol 2 packet parsing and expression mapping. Thanks to [UnifiedPicoModule](https://github.com/WolalaQAQ/UnifiedPicoModule) for its [protocol documentation](https://github.com/WolalaQAQ/UnifiedPicoModule/blob/main/docs/protocol.md) and [expression slot definitions](https://github.com/WolalaQAQ/UnifiedPicoModule/blob/main/Core/Contracts.cs). We also consulted the [VRCFT PICO setup guide](https://docs.vrcft.io/docs/hardware/vr/pico/pico4pe) and [PICO's Unity face-tracking documentation](https://developer.picoxr.com/document/unity/face-tracking/). See the [PICO Connect source notes](plugins/pico-connect/README.md#sources-and-limits) for protocol coverage.

## Get started on Windows

Steam Link and PICO Connect support restricted mode. In **Overview → Device setup**, review the local UDP port and choose **Allow restricted access and enable** to have the host receive packets. To change a restricted port, revoke access, save the new port in plugin settings and grant access again. See [plugin permissions](docs/plugin-permissions.md) for the SDK and manifest contract.

In **Plugins → Plugin repository**, enter a trusted public HTTPS index URL to browse packages. Choose **Download and inspect**, check the source and permissions, then confirm installation or replacement. See [how to use or publish a repository](docs/plugin-repositories.md).

Before a plugin can run, open **Plugins → Review permissions**. Check the source, ID and version. For compatible plugins, review the requested loopback port and choose restricted access. Windows AppContainer runs a read-only copy with temporary session data. If isolation fails, the host stops the launch. Choose **Allow native access and enable** only if you trust it with your files, network and devices. Existing enabled preferences are preserved while waiting. Disabling preserves permission. **Revoke access and disable** removes it. Changed files require another review.

In **Plugins**, choose **Install from ZIP** and review the ID, version, publisher and digest. The publisher is self-reported and the digest only identifies content. Local restricted and native packages install disabled. **Uninstall plugin** stops the plugin, revokes access and keeps its settings. On reinstall, select reuse to keep those settings. Leaving it unchecked replaces them with defaults.

To update a local plugin, select a ZIP with the same ID. Compare the publisher, version, capabilities and requested access. Choose a new grant to test the replacement, even if the plugin is disabled. The host switches versions after a successful handshake and preserves settings and enabled state. A failed trial leaves the old version selected and resumes it only if enabled and still authorized. Rollback cannot undo changes a native plugin makes outside the host.

Try [Loopback Eye](examples/loopback/README.md) to build a restricted plugin and test left eye openness from simulated UDP input without hardware.

Use **Plugins → Plugin settings** on drivers with a [configuration form](docs/plugin-forms.md). You can edit a disabled plugin without granting access. Save the UDP port for Steam Link or PICO Connect and check device status. A busy port may prevent a running driver from applying the saved value.


1. Build the desktop app with `./build/build-desktop.ps1` in PowerShell. The output is `build/bin/vrcft-go2.exe`, with the included plugins under `build/bin/plugins/`. Run `./build/release-windows.ps1` to generate all four [Windows x64 release artifacts](build/README.md#windows-x64-release) in `build/bin/release/`.
2. Open **Overview → Device setup**. Select Steam Link or PICO Connect, check the port and follow the device instructions. Review access before enabling the plugin. Choose **Test input** to check for new frames without VRChat. Closing the dialog ends the test and leaves the plugin enabled. Check the Avatar OSC directory and optional fallback in **Settings**.
3. If using Steam Link, enable its eye and face tracking sharing and OSC output in Steam Link / SteamVR. Match its output port to the plugin's `listenPort` (default `9015`), then enable **Steam Link** on the **Plugins** page. See the [Steam Link setup guide](plugins/steamlink/README.md) for details.
   If using PICO Connect, see the [PICO Connect setup guide](plugins/pico-connect/README.md). Use transfer setting 2. In restricted mode, Device setup checks PICO Connect and its transfer setting on demand.
4. Open VRChat and check **Overview** for the active avatar, plugin activity, and OSC target. If tracking does not reach the avatar, open **Diagnostics** to inspect the startup state and recent logs.

The Steam Link plugin implements a documented OSC profile. Production testing with Steam Link connected to a Pico 4 Pro confirmed correct eye tracking data; expression and other tracking parameters were not verified in that test. Automated tests use synthetic packets. See the [plugin's documented limits](plugins/steamlink/README.md#input-evidence-and-limits).

## Recover from a plugin failure

After five consecutive retryable failures, automatic restarts pause for that plugin. The app remembers the pause across launches. If saving the pause fails, disable the plugin before closing the app. Check its settings and files before granting access again.

In **Plugins**, choose **Check file integrity** to compare files with the installation record or the directory snapshot. A failed check on an authorized installation stops the plugin and keeps your enabled preference. The check runs on demand, grants no access and cannot verify the publisher.

Close the app and run `.\vrcft-go2.exe --safe-mode` in PowerShell from the installation directory. This launch skips invalid directory entries and pauses all plugins while preserving enabled preferences. In **Plugins**, disable a faulty entry, revoke access or uninstall a managed plugin. Start normally to resume enabled and authorized plugins. Repair invalid built-in or development files in their original locations before normal startup.

If Windows holds files open during uninstall, the plugin stays disabled and loses its grant. Close the program holding the files and choose **Retry cleanup**, or restart to retry automatically. Settings are retained.

## Diagnostics

On Windows, the app stores redacted JSON-line logs in `%APPDATA%\vrcft-go\logs\`. The **Diagnostics** page shows recent records and retains a startup failure even when the app cannot start its tracking backend. Use **Copy diagnostics** when reporting an issue.

## Project documentation

For development, architecture, and package checks, see the [project specifications](docs/project/README.md). The completed milestone plan and last generated status are kept in the [project completion archive](docs/project/archive/2026-12-09-project-completion/README.md).
