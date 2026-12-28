# Build Directory

The build directory is used to house all the build files and assets for your application. 

## Windows x64 release

Run once from the repository root in Windows PowerShell 5.1 or PowerShell 7.

```powershell
.\build\release-windows.ps1
```

Use the normal Windows build prerequisites (Git, Go, Wails v2, Node.js and pnpm).
The script looks for NSIS on PATH and in the standard installation directories.
If missing, it uses curl.exe to cache the portable NSIS 3.13 archive under
`.tmp`, verifies its pinned SHA-256 and extracts it for this build only.
For offline builds, provide NSIS locally and populate dependency caches first.

Publish the four files in `build/bin/release/`.

| File | Contents |
| --- | --- |
| `vrcft-go2-windows-x64.exe` | Standalone desktop executable. No plugins directory required. |
| `vrcft-go2-windows-x64-bundle.zip` | Desktop executable, Steam Link and PICO Connect. Extract the whole archive before running. |
| `vrcft-go2-windows-x64-core-setup.exe` | Desktop installer without bundled plugins. |
| `vrcft-go2-windows-x64-bundle-setup.exe` | Desktop installer with two independently selectable plugins, both checked by default. |

The installers target Windows x64 and include the Wails WebView2 bootstrapper.
Installing a plugin does not grant permission to run it. Deselecting a component
does not remove a previously installed copy. The script replaces the four release
files on subsequent runs. It does not sign, upload or run the installers.

## Windows desktop and bundled plugins

Run `./build/build-desktop.ps1` from PowerShell to produce
`build/bin/vrcft-go2.exe` and the builtin plugin layout
`build/bin/plugins/steamlink/{manifest.json,steamlink-plugin.exe}` and
`build/bin/plugins/pico-connect/{manifest.json,pico-connect-plugin.exe}`. It uses
the current checkout's absolute `.go-gocache` path.

Use `./build/build-desktop.ps1 -NSIS` to stage the same files before Wails invokes
the existing NSIS installer project. The installer copies the plugin alongside the
desktop executable. Use `./build/build-steamlink.ps1 -PluginRoot <root>` or
`./build/build-pico-connect.ps1 -PluginRoot <root>` for a development-root plugin build.

Plugin roots are selected by the user through application settings. The scripts do
not edit settings or enable plugins. See
[plugins/steamlink/README.md](../plugins/steamlink/README.md) for discovery,
duplicate-ID, port, source-provenance, fixture, and hardware-support details.

The structure is:

* bin - Output directory
* darwin - macOS specific files
* windows - Windows specific files

## Mac

The `darwin` directory holds files specific to Mac builds.
These may be customised and used as part of the build. To return these files to the default state, simply delete them
and
build with `wails build`.

The directory contains the following files:

- `Info.plist` - the main plist file used for Mac builds. It is used when building using `wails build`.
- `Info.dev.plist` - same as the main plist file but used when building using `wails dev`.

## Windows

The `windows` directory contains the manifest and rc files used when building with `wails build`.
These may be customised for your application. To return these files to the default state, simply delete them and
build with `wails build`.

- `icon.ico` - The icon used for the application. This is used when building using `wails build`. If you wish to
  use a different icon, simply replace this file with your own. If it is missing, a new `icon.ico` file
  will be created using the `appicon.png` file in the build directory.
- `installer/*` - The files used to create the Windows installer. These are used when building using `wails build`.
- `info.json` - Application details used for Windows builds. The data here will be used by the Windows installer,
  as well as the application itself (right click the exe -> properties -> details)
- `wails.exe.manifest` - The main application manifest file.
