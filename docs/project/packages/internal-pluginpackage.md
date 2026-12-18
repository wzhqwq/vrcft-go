---
id: internal-pluginpackage
kind: go-package
path: internal/pluginpackage
depends_on: [internal-plugins]
checks:
  - id: package-tests
    description: Build and run available package tests on Windows
    type: command
    command: go-test
    args: [./internal/pluginpackage]
    weight: 1
    required: true
---
# Package: internal/pluginpackage

WriteIndex and Repository use the same schema and naming constraints. Downloads require direct public HTTPS, a matching ZIP hash and a matching inspected manifest. See [plugin repositories](../../plugin-repositories.md).

Manifest validation includes optional configForm declarations. Package round trips preserve explicit zero bounds and omit integer bounds on other controls. See the [form contract](../../plugin-forms.md).

Pack, inspect, extract and verify Windows packages. Schema 1 adds a generated package.json with the Windows architecture, requested mode, optional UDP port and publisher, and per-file SHA-256 hashes. The preview digest also covers package.json. Require the preview digest at extraction and verify the installed directory again before authorization and launch.

Limit archives to 256 entries, 128 MiB per file, 256 MiB total uncompressed and 64 KiB per metadata document. Reject ambiguous Windows paths, conflicting names, incompatible executable headers and unexpected files. The digest binds the preview to the payload. It cannot authenticate a publisher.
