---
id: cmd-pluginpack
kind: go-package
path: cmd/pluginpack
depends_on: [internal-pluginpackage]
checks:
  - id: package-tests
    description: Build and run available package tests on Windows
    type: command
    command: go-test
    args: [./cmd/pluginpack]
    weight: 1
    required: true
---
# Package: cmd/pluginpack

Use the -index flag with a new JSON destination and one or more existing ZIPs to generate a static catalog. See [plugin repositories](../../plugin-repositories.md).

Create or inspect a ZIP without executing its contents. Both operations print a JSON preview. Use a clean source directory containing manifest.json, the Windows executable and required libraries. The destination must be new. With the repository Go cache configured and Steam Link built, run

```powershell
go run ./cmd/pluginpack -mode native ./build/bin/plugins/steamlink ./steamlink-example.zip
go run ./cmd/pluginpack -inspect ./steamlink-example.zip
```

The existing Steam Link adapter opens its own socket. For a client implementing host-mediated UDP, use the default restricted mode with `-udp <port>`. The optional publisher label is unverified. Neither command installs or authorizes a plugin.
