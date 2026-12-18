---
id: internal-pluginaccess
kind: go-package
path: internal/pluginaccess
depends_on: []
checks:
  - id: package-tests
    description: Build and run available package tests on Windows
    type: command
    command: go-test
    args: [./internal/pluginaccess]
    weight: 1
    required: true
---
# Package: internal/pluginaccess

A pause replaces only the exact matching grant with a suspended record. Checks and launches reject that record until fresh approval. Ordinary records omit the pause field to preserve canonical bytes. If persistence fails the current process still blocks launches.

A host-private Gate persists explicit grants by plugin ID, installation identity, payload digest, mode and optional UDP port. A single host shares one Gate. Neither publisher nor signing state participates in the decision.

The launcher must honor session cancellation and enforce process isolation separately. Restricted UDP delivery uses the approved IPv4 loopback port, a one-packet queue and a per-second budget of 2048 packets and 4 MiB. Run race tests with real loopback sockets.
