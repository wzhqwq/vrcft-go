# Loopback Eye

This Windows example turns one unsigned byte per UDP packet into left eye openness. A value of 0 closes the eye, 153 produces 0.6, and 255 opens it fully. The example uses the host relay and needs restricted mode. It does not open a network socket itself.

## Build a local ZIP

Run in PowerShell from the repository root. Use a new output directory for each build.

```powershell
$repoRoot = (git rev-parse --show-toplevel).Trim()
$env:GOCACHE = Join-Path $repoRoot '.go-gocache'
New-Item -ItemType Directory -Force -Path $env:GOCACHE | Out-Null
$out = Join-Path $repoRoot ('build/bin/eye-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $out | Out-Null
Copy-Item -LiteralPath examples/loopback/manifest.json -Destination $out
go build -o "$out/loopback.exe" ./examples/loopback
go run ./cmd/pluginpack -mode restricted -udp 19015 $out "$out.zip"
go run ./cmd/pluginpack -inspect "$out.zip"
Write-Output "$out.zip"
```

In Plugins, choose **Install from ZIP**, inspect the ID `example.loopback`, then install. Review permissions and choose **Allow restricted access and enable**. Open Processing and preview Left Openness. An Avatar is optional. For an unambiguous result, disable other sources of the same channel during the test.

Send a changing value for ten seconds from another PowerShell window.

```powershell
$udp = [System.Net.Sockets.UdpClient]::new()
try {
    $udp.Connect('127.0.0.1', 19015)
    foreach ($i in 0..199) {
        $sample = [byte[]]@([byte](127.5 * (1 + [Math]::Sin($i / 10))))
        $udp.Send($sample, 1) | Out-Null
        Start-Sleep -Milliseconds 50
    }
} finally {
    $udp.Dispose()
}
```

If the port is in use, choose a different port when packing and sending. Reinstall and confirm the new permission. The relay accepts local datagrams without authenticating their sender. Validate packet length and values in the driver.

## Live configuration

While sending 153, open **Plugin settings** on the Loopback Eye card and enable **Invert openness**. Save, then check Left Openness again. The expected value changes from 0.6 to 0.4 without restarting the plugin or changing the authorized port. Restore defaults and save to return to 0.6. See the [form contract](../../docs/plugin-forms.md).

## Driver lifecycle

Call `pluginruntime.OpenLoopback(ctx)` before `pluginruntime.Main`. The host checks process identity on both pipes, negotiates the UDP extension and waits for the plugin handshake before forwarding packets. Read packets from `Driver.Run` while consuming control events. Cancellation closes the input stream. Any data written in `VRCFT_DATA_DIR` is temporary for the current process session.

Run the real Windows integration test using the cache configured above.

```powershell
$env:VRCFT_TEST_APPCONTAINER = '1'
go test -count=1 ./examples/loopback
```
