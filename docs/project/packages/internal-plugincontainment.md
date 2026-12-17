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

Windows launches each restricted session suspended in a fresh AppContainer with no requested network capabilities. The host verifies the token before resuming. A job limits the session to a single process and terminates it on job close. The package copy is verified under a read-only ACL. A separate writable directory and profile are temporary. The child receives an explicit environment. Both pipe clients must match the launched PID. The host waits for the authenticated v1 handshake before forwarding any datagrams.

In a normal Windows user session with the repository cache configured, run

```powershell
$env:VRCFT_TEST_APPCONTAINER = '1'
go test -count=1 -v ./internal/plugincontainment ./internal/plugininstall ./examples/loopback
```

The probe creates temporary AppContainer profiles and launches a test helper. It exercises ACLs, named pipe client identity, job termination, child process restrictions and TCP/UDP loopback. A normal test run skips the opt-in probe. The package and example tests exercise port conflicts, persisted consent, restricted launch, UDP delivery, tracking frames and shutdown. These tests do not cover direct connections to external hosts.
