# Plugin repositories

## Browse an index

Open **Plugins → Plugin repository**, enter the public HTTPS index URL from the maintainer, then choose **Load catalog**. The optional remembered address is stored in the desktop web view. Loading the catalog always requires a click. You can search by name or ID and compare an installed version with the listed one.

**Download and inspect** fetches just the selected ZIP. The host compares the archive SHA-256 with the index and checks that the manifest ID, name and version match. The confirmation screen shows the package content digest, which is distinct from the archive hash. Neither digest establishes the author's identity. A server operator can change both files. Verify the source before granting access.

New installations stay disabled until you approve a mode. Replacing an installed package always requires explicit trial authorization. The review highlights changes to the repository URL or the self-reported publisher. The application retains the index URL with the active installation. It never grants access based on that URL. Local ZIP installation remains available offline.

## Publish a static catalog

Use one folder per Windows architecture. Build packages with [pluginpack](project/packages/cmd-pluginpack.md), then run the following in PowerShell from the repository root with the ZIP files in the destination folder.

```powershell
$repoRoot = (git rev-parse --show-toplevel).Trim()
$env:GOCACHE = Join-Path $repoRoot '.go-gocache'
New-Item -ItemType Directory -Force -Path $env:GOCACHE | Out-Null
go run ./cmd/pluginpack -index ./release/index.json ./release/eye.zip ./release/face.zip
```

The output must be a new file. Upload the unchanged ZIPs alongside the index. Share the index address, such as `https://example.org/plugins/index.json`. The example address is illustrative. There is no bundled repository URL.

- Use a public DNS name with HTTPS on the default port. The client connects directly. Redirects, proxy-only endpoints, private IPs, credentials, query strings, fragments and URL escapes are unsupported.
- Keep paths within 180 bytes and eight components. Use ASCII letters, digits, periods, underscores and hyphens. Avoid Windows device names. The index ends in `.json`. Each archive uses a simple filename ending in `.zip`, without subdirectories.
- Schema 1 contains `schemaVersion` and a `packages` array. Each record contains `id`, `name`, `version`, `file` and lowercase `sha256` over the complete ZIP. Use one entry per ID and unique filenames. The bundled IDs `steamlink` and `pico-connect` are reserved.
- The catalog limit is 256 entries and 1 MiB. Each archive is limited to 258 MiB and is subject to the [package checks](project/packages/internal-pluginpackage.md). Index and download timeouts are 15 seconds and two minutes respectively.
