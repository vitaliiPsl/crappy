# Terminal appearance

Set `tui` in `~/.crappy/settings.yaml` and restart the terminal client. The daemon can keep running.

```yaml
tui:
  theme: dracula
  rendering: markdown
  colors:
    primary: "#89DDFF"
    surface: "#343746"
```

The default `dark` theme keeps the terminal background. The `light` and `dracula` themes set their own background. Each preset also selects a syntax highlighting theme for fenced code.

Use `colors` to override individual values. Supported keys are `primary`, `text`, `subtle`, `muted`, `success`, `warning`, `error`, `surface` and `background`. Quote each `"#RRGGBB"` value so YAML reads it as text. The composer, questions and user messages share the surface color.

The default `markdown` renderer formats completed assistant messages. Choose `plain` to keep Markdown markup visible. User input and streaming replies always display as plain text.
