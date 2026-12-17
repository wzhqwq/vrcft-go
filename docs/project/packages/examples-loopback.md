---
id: examples-loopback
kind: go-package
path: examples/loopback
depends_on: [pkg-pluginapi, pkg-pluginruntime, pkg-trackingmodel]
checks:
  - id: package-tests
    description: Build the Windows UDP relay example and run enabled tests
    type: command
    command: go-test
    args: [./examples/loopback]
    weight: 1
    required: true
---
# Package: examples/loopback

[Loopback Eye](../../../examples/loopback/README.md) demonstrates the receive-only UDP extension. It accepts one byte and publishes left openness through the SDK. It has no direct socket or persistent data dependency.

With VRCFT_TEST_APPCONTAINER=1 the Windows test packages the test executable with the example manifest, installs it, authorizes restricted access, activates an eye subscription and verifies the actual frame delivered to the manager sink before uninstall.
