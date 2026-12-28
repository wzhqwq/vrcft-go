# Plugin permissions

Tracking capabilities such as eye and expression describe output. They grant no system access. The host asks the user to review each installation regardless of publisher, signature or source.

## Declare restricted execution

A directory driver opts in through `manifest.json`. An empty `"permissions": {}` requests the isolated package, temporary data directory and host IPC only. Omit the field for legacy native-only drivers. For a fixed receive-only endpoint, use `"permissions": {"loopbackUDP": 9015}`.

A configurable endpoint also requires the matching integer field in the [settings form](plugin-forms.md). The following fragment uses the Steam Link defaults.

```json
{
  "permissions": {"loopbackUDP": 9015, "portSetting": "listenPort"},
  "configForm": {
    "fields": [
      {"key": "listenPort", "type": "integer", "min": 1, "max": 65535, "default": "9015", "en-US": "Local UDP port", "zh-CN": "本机 UDP 端口"}
    ]
  }
}
```

For local or repository ZIPs, use `pluginpack -mode restricted -udp 9015` with the same default port. Omit the UDP flag for a package without a relay. The host rejects conflicting declarations. Existing archives without a manifest permission block retain their package-level declaration.

## Receive datagrams

Implement `pluginapi.LoopbackDriver` and call `pluginruntime.MainWithLoopback(driver)`. The SDK negotiates the relay before the normal control handshake and calls `UseRelay(pluginapi.DatagramInput)` before `Run`. Read complete datagrams through `ReadFrom` with a 65535-byte buffer. The relay provides no sender address. Close the input on shutdown to interrupt reads. The native implementation opens its own socket only when no relay was supplied. See [Steam Link](../internal/steamlink/receiver.go) and [PICO Connect](../internal/picoconnect/driver.go).

The host binds only the reviewed IPv4 loopback port and limits traffic to 2048 packets and 4 MiB per second per session. Packets may be dropped under load. Validate every packet as untrusted input. The grant does not allow arbitrary network requests, process enumeration or reading vendor settings. PICO setup runs on demand in the host and shows only status to the user.

## Change access

The host verifies the installation and content digest at startup. A restricted directory launch copies regular files into a fresh package directory and checks the copied bytes against the approved digest. A port change invalidates the pending review. Revoke an active restricted grant before editing the port, then confirm the new endpoint. Replacement trials with retained settings check the effective port against the review again.

An isolation or relay failure stops startup. Native compatibility requires explicit consent and runs with the current user's privileges. Revocation prevents further launches under that grant and stops the current session.
