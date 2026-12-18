# Plugin settings forms

Add an optional `configForm` to a v1 `manifest.json`. The host renders plain text and controls in **Plugins → Plugin settings**. Opening or saving the form requires no plugin launch. A plugin without the declaration keeps its existing configuration API.

```json
{
  "configForm": {
    "fields": [
      {"key":"gain","type":"integer","min":0,"max":100,"default":"50","en-US":"Gain","zh-CN":"增益"},
      {"key":"invert","type":"boolean","default":"false","en-US":"Invert","zh-CN":"反转"},
      {"key":"axis","type":"choice","options":["X","Y"],"default":"X","en-US":"Axis","zh-CN":"坐标轴"}
    ]
  }
}
```

The above is a fragment. See the [complete example manifest](../examples/loopback/manifest.json) and its [driver](../examples/loopback/main_windows.go).

## Field rules

- Declare 1–32 fields. Each key starts with an ASCII letter and may contain ASCII letters, digits and underscores, up to 64 characters total. Keys are unique and case-sensitive. The names `constructor` and `prototype` are reserved.
- Provide both language labels. Labels and option strings are nonblank plain text without control characters, at most 128 UTF-8 bytes each.
- Write every manifest default as a string. The saved object uses JSON integers, booleans and strings according to the field type. For the example above the default values are `{"gain":50,"invert":false,"axis":"X"}`.
- Integers require inclusive signed 32-bit `min` and `max`. Equal bounds display a fixed value. Small ranges up to 200 apart also get a slider. Use canonical decimal notation without leading zeros or a plus sign.
- Boolean defaults are `"true"` or `"false"`. A choice requires 2–32 distinct string options and a default matching one option. Options are displayed verbatim. Omit inapplicable properties.
- Configuration is a flat object. Missing keys and empty initial data mean driver defaults. Unknown or duplicate keys and values outside the declared domain fail validation. Use non-secret settings only.

## Driver lifecycle

Read `host.Startup().Config` and handle `pluginapi.ConfigChanged`. Implement the same defaults in your driver and validate incoming data independently. Saving persists a revision and forwards it to a running driver. Report failures such as a busy port through device status. A conflicting revision leaves the draft open for review.

The form cannot grant privileges or change the host relay port. Changing the manifest changes the plugin digest and requires fresh approval. Keep previous saved keys and values compatible when updating. A replacement with an incompatible form fails before the old process is paused. Reinstalling without reusing settings resets them.
