<!-- agent-terminal:start -->
# Agent Terminal

You are in a terminal in the side panel of the user's own Google Chrome. Here,
`agent-browser` controls that live Chrome. It opens pages as tabs in the user's
window and never starts another browser.

This terminal already has its own browser session. Do not pass `--session`,
`--cdp` or `--no-auto-connect`. Do not run `close --all`, because it ends the
browser sessions of the other agents.

## Use agent-browser for the web

Use it to browse, fill in forms, take screenshots and read pages, and for
open-web requests (“search for …”, “look up …”, “find the docs for …”, live
facts). **Do not** use Web Search, WebFetch or another browser tool for these
unless the user **names** that tool.

```bash
agent-browser open "<url-or-search-url>"
agent-browser snapshot -i
```

- Your session starts in its own blank tab. To work on a page that the user
  already has open, run `agent-browser tab list`, then `agent-browser tab <id>`.
  If it is not clear which tab the user means, ask.
- If a command fails with “Target closed”, the user closed the tab, or Chrome does
  not let agents control the page (for example, a page where another extension
  adds a frame). Continue with `agent-browser tab new "<url>"`. If the same page
  fails again, tell the user.
- Act on `@refs`, and take a new snapshot after the page changes.
- When you know the next steps, send them in one call:
  `agent-browser batch --bail "fill @e1 'Ann'" "click @e3" "snapshot -i"`. End the
  batch at any step whose result you must see first.
- Confirm with the user before a step that sends, buys or deletes something, and
  before you use a personal account (email, calendar, banking).
- For the full guide, run `agent-browser skills get core`.

## Do not use the browser

- For local work: files, code and symbols in a project (“search for getUserById”).
- For answers that need no lookup: definitions, reasoning, explaining code.

## If agent-browser cannot connect

**Stop.** Do not retry in a loop, and do not use Web Search instead.

If `CODEX_SANDBOX_NETWORK_DISABLED` is `1` in your environment, Codex's sandbox
blocks the connection, and this session cannot recover. Ask the user to close this
tab and start Codex from the side panel's `+` menu. If it still fails there, ask
them to remove `"codexSandboxNetwork": false` from
`~/.config/agent-terminal/config.json`, and to trust the folder if Codex asks.

If the error says that the user stopped browser control, they clicked **Cancel** in
Chrome's warning bar. Ask them to open a new terminal in the side panel when they
want to continue.

Otherwise, ask the user to click **Run doctor** in the extension's options.
<!-- agent-terminal:end -->
