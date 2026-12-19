# apps/learningpaths/

- Per-user: another user's path reads as not-found. MCP write tools scope by context, never by argument.
- Create/Update replace the whole path tree; `RecordItemProgress` is the one single-item write.
- Todoist connections are per-user (`learningpaths.oauth_connections`), separate from admin `global.oauth_connections`; only the active module's items are tasks.
- Authoring guidance for agents lives in the tool descriptions and `mcp/guide.go`.
