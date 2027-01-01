<p align="center">
  <img src="media/agent-terminal-logo.png" width="128" alt="Agent Terminal logo">
</p>

<h1 align="center">Agent Terminal</h1>
<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white" alt="Go"></a>
  <a href="https://developer.chrome.com/docs/extensions/mv3/"><img src="https://img.shields.io/badge/Chrome-MV3-4285F4?logo=googlechrome&logoColor=white" alt="Chrome"></a>
</p>

<p align="center">
An integrated terminal in your browser that lets you use AI coding agents to control live tabs (works with Claude Code, Codex, Cursor, Hermes, and more).
</p>

https://github.com/user-attachments/assets/4a35a440-5a95-40eb-a6b8-d0e51e34b9f6

Connect your agents to Chrome with interactive browser automation, in Chrome’s side panel, on your live tabs.

**Note:** this project is experimental. Agents can control your live Chrome and run shell commands on your machine. Use with care.

## Why Agent Terminal

This extension lets coding agents drive the page you’re looking at: open, click, fill, snapshot in your real Chrome, while you watch and intervene.


|                             | Agent Terminal                                   | IDE / Terminal.app alone                   |
| --------------------------- | ------------------------------------------------ | ------------------------------------------ |
| Interactive browser + agent | Side panel interaction next to live browser tabs | Easy to spawn invisible tabs you never see |
| You stay in the loop        | Same window (watch the agent, take over anytime) | Automation often runs off-screen           |
| One-click agents            | Claude / Codex / Cursor / Hermes / OpenClaw      | Manual shells and PATH                     |


## Quick start

You need Google Chrome and a coding agent, such as Claude Code or Codex.

**1. Install.** On macOS or Linux, run this in your terminal:

```sh
curl -fsSL https://github.com/rishiskhare/agent-terminal/releases/latest/download/install.sh | sh
```

On Windows, run this in PowerShell:

```powershell
irm https://github.com/rishiskhare/agent-terminal/releases/latest/download/install.ps1 | iex
```

This puts Agent Terminal in `~/Applications/AgentTerminal`, or in `%LOCALAPPDATA%\Programs\AgentTerminal` on Windows. It includes [agent-browser](https://github.com/vercel-labs/agent-browser), the tool that controls Chrome, and does not change a copy that you already have.

**2. Add the extension.** Open `chrome://extensions`, turn on **Developer mode**, click **Load unpacked** and choose the `extension` folder in the `AgentTerminal` folder. The install command prints its full path. On Windows, paste that path into the folder window, because `AppData` is hidden.

Now click the Agent Terminal icon and start an agent. While an agent controls Chrome, Chrome shows a warning bar. Click **Cancel** in it to stop the agent. To continue, open a new terminal in the side panel.

### Update, repair or uninstall

- **Update or repair:** run the install command again, then click reload on Agent Terminal at `chrome://extensions`. To see what is wrong, click **Run doctor** in the extension’s options.
- **Uninstall:** run `~/Applications/AgentTerminal/agent-terminal uninstall` and follow the steps that it prints. In PowerShell on Windows, run `& "$env:LOCALAPPDATA\Programs\AgentTerminal\agent-terminal.exe" uninstall`.

## How it works

Agents control Chrome with Vercel’s [agent-browser](https://github.com/vercel-labs/agent-browser) CLI. The extension passes its commands to Chrome through Chrome’s [debugger API](https://developer.chrome.com/docs/extensions/reference/api/debugger), so you do not turn on remote debugging. Each terminal connects through its own secret local address, which websites cannot use. Agent Terminal does not add heavy MCP servers or a custom automation stack.

It is a real terminal in Chrome’s side panel: your shell, local files, `git`, language toolchains, existing CLI/agent tools, and whatever else is on your `PATH`. Side-panel terminals start in `~/.local/share/agent-terminal/workspace`. Its `AGENTS.md` tells coding agents to use agent-browser on your live Chrome tabs, and you can add your own instructions outside the marked block. Agents in your other terminals are not affected. OpenClaw uses its own workspace, so it does not read this file.

Because it is just a terminal, you can also run any other browser automation that you prefer, such as Playwright, Puppeteer or Selenium. Only agent-browser is set up to control your live Chrome.

## Usage

- **Browse freely:** while your agent browses the web, you can browse other tabs. No need to keep the agent’s working tab in focus.
- **Tabs:** up to 8 terminals per Chrome window
- **One-Click Agent Launcher:** `+` runs your last agent; dropdown menu for Claude, Codex, Cursor, Hermes, OpenClaw, or Terminal
- **Codex:** start it from the menu. The menu lets Codex’s sandbox use the network, which it needs to reach Chrome. To turn this off, set `"codexSandboxNetwork": false` in the config file
- **Settings:** shell, theme, font size, env, and Run doctor in Chrome extension options

## Features

- **Session survival:** close the side panel and reopen later; the agent is still running
- **Isolated sessions:** concurrent agents each get their own browser session and tab, which other running agents cannot see
- **Live Chrome only:** agents use the Chrome that you have open and do not start another browser
- **Setup doctor:** checks the extension connection, agent-browser and your agents

## Build from source

You need [Go](https://go.dev/) 1.24+ and [Node.js](https://nodejs.org/en) 22.12+.

```sh
git clone https://github.com/rishiskhare/agent-terminal.git
cd agent-terminal
npm install -g agent-browser
go build -o agent-terminal .
./agent-terminal install
cd extension
npm install
npm run build
```

Then load the `extension/dist/chrome-mv3` folder in Chrome. Run the tests with `go test ./...`, and with `npm run test:e2e` in the `extension` folder.

## Contributing

PRs welcome. For large changes, open an issue first. Keep the extension’s permissions to a minimum, and keep browser automation on the user’s live Chrome.

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE). Based on [Tweety](https://github.com/pomdtr/tweety) by Achille Lacoin.
