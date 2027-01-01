# Assistant identity and instructions

Crappy uses its [built-in identity](../internal/assistant/identity.md) by
default. Set `identity` in the assistant YAML config to replace it. A blank
value keeps the default.

```yaml
identity: |
  You are a personal research assistant.
  Verify claims and make uncertainty clear.
```

The file contributor reads instructions each time Crappy builds the agent.

1. **User instructions** come from `AGENTS.md` and `CLAUDE.md` beside the
   file selected by `config_path`. Keep this directory under your control.
2. **Local instructions** come from the same filenames along the path from
   the filesystem root to the working directory, skipping the config directory.
   More specific guidance takes precedence within its directory.

Either filename works. When both exist, Crappy reads `AGENTS.md` first.
Move personal preferences from the former `instructions` config key to
either user instruction file and remove the old key.
