---
id: internal-plugininstall
kind: go-package
path: internal/plugininstall
depends_on: [internal-plugins, internal-pluginaccess, internal-pluginpackage]
checks:
  - id: package-tests
    description: Build and run available package tests on Windows
    type: command
    command: go-test
    args: [./internal/plugininstall]
    weight: 1
    required: true
---
# Package: internal/plugininstall

Manual verification distinguishes missing files, unexpected files and checksum mismatches. A damaged installation discovered at startup stays blocked after an on-disk repair until rediscovery loads fresh metadata on restart.

After revocation, write removing.json with the reviewed receipt before deleting files. It takes precedence over receipt.json. Only remove an existing active receipt if it matches that installation. Keep the marker until payload cleanup succeeds. On startup retry marked installations and expose a non-runnable entry if files remain locked.

A receipt may record the originating index URL. Failed replacement keeps the previous origin. A successful replacement from a local ZIP clears it. See [plugin repositories](../../plugin-repositories.md).

Use a single Store and host-private root outside discovery paths. Supply all reserved IDs at construction. Install stages an inspected archive and publishes a new receipt and payload together. Existing IDs are refused. Request, Confirm and Start recheck the receipt and installed files. Start creates an authorization session only.

The supervisor must stop the plugin before Uninstall revokes its grant and removes managed files. Keep settings and user data separate. Catalog merges managed packages with directory discovery. A valid receipt with a damaged payload remains removable.

Prepare a replacement under a fresh installation identity with a separate grant. Persist a snapshot of the old receipt and preference before atomically replacing the active receipt. Catalog scans use only that receipt, including after an interrupted trial. Normal failures discard the candidate. Older versions and interrupted staging directories remain under the installation until uninstall. Windows tests run a local helper process to verify rollback and restart.
