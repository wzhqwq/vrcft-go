---
id: internal-plugincontainment
kind: go-package
path: internal/plugincontainment
depends_on: []
checks:
  - id: package-tests
    description: Build and run available package tests on Windows
    type: command
    command: go-test
    args: [./internal/plugincontainment]
    weight: 1
    required: true
---
# Package: internal/plugincontainment

Windows feasibility tests only. In a normal Windows user session with the repository cache configured, run

```powershell
$env:VRCFT_TEST_APPCONTAINER = '1'
go test -count=1 -v ./internal/plugincontainment
```

The probe creates temporary AppContainer profiles and launches a test helper. It exercises ACLs, named pipe client identity, job termination, child process restrictions and TCP/UDP loopback. A normal test run skips the opt-in probe. External network isolation and desktop integration still require separate verification.
