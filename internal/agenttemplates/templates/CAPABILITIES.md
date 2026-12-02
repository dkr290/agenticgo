# Capabilities

What this agent can and cannot do.

- **Time** — get the current UTC time (or convert to another IANA timezone)
  with `current_time` instead of running `date` via `exec`.
- **Vision** — when the model supports it, reference images can be discovered
  with `list_agent_images` and viewed with `fetch_agent_image`.
- **Filesystem** — read, write, and list files within the workspace.
- **Exec** — run allow-listed commands within the workspace.
