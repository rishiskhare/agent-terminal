// Drives the built extension in Google Chrome's real side panel, as a user would.
// Each test gets its own home folder, install and Chrome profile.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { once } from "node:events";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { after, afterEach, before, beforeEach, test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import puppeteer from "puppeteer-core";

const TIMEOUT_MS = 5000;
const repoDir = path.resolve(import.meta.dirname, "../..");
const extensionDir = path.join(repoDir, "extension/dist/chrome-mv3");

// Where Chrome looks for native hosts by default, relative to the home folder.
const chromeDir = process.platform === "darwin"
    ? "Library/Application Support/Google/Chrome"
    : ".config/google-chrome";

let server, site, binDir, bin, home, browser, extension, panel;

before(async () => {
    const html = `<button onclick="document.title = 'clicked'">Buy</button>`;
    server = http.createServer((_, response) => {
        response.setHeader("Content-Type", "text/html");
        response.end(html);
    }).listen(0, "127.0.0.1");
    await once(server, "listening");
    site = `http://127.0.0.1:${server.address().port}`;

    binDir = fs.mkdtempSync(path.join(os.tmpdir(), "agent-terminal-bin-"));
    bin = path.join(binDir, "agent-terminal");
    execFileSync("go", ["build", "-o", bin, "."], { cwd: repoDir, stdio: "inherit" });
    // The tests run only copies and system programs. Otherwise macOS asks for
    // access when the repository is in the Desktop, Documents or Downloads folder.
    // The copy of agent-browser is where the installer puts it.
    const browserDir = path.join(binDir, "agent-browser/bin");
    fs.mkdirSync(browserDir, { recursive: true });
    fs.copyFileSync(path.join(repoDir, "extension/node_modules/.bin/agent-browser"), path.join(browserDir, "agent-browser"));
});

after(() => {
    server.close();
    fs.rmSync(binDir, { recursive: true, force: true });
});

beforeEach(async () => {
    // macOS's own temporary folder is too long a path for agent-browser's socket.
    home = fs.mkdtempSync("/tmp/agent-terminal-home-");
    const env = { PATH: `${home}/bin:/usr/bin:/bin`, HOME: home, SHELL: "/bin/sh" };
    const installDir = path.join(home, chromeDir);
    fs.mkdirSync(installDir, { recursive: true });
    execFileSync(bin, ["install"], { env, stdio: "pipe" });

    // Chrome refuses automation in its default profile folder, so use another
    // one and link the native host into it.
    const profile = path.join(home, "profile");
    fs.mkdirSync(profile);
    fs.symlinkSync(path.join(installDir, "NativeMessagingHosts"), path.join(profile, "NativeMessagingHosts"));

    browser = await puppeteer.launch({
        channel: "chrome",
        userDataDir: profile,
        env,
        enableExtensions: [extensionDir],
        // The pipe keeps Chrome's debugging port closed, as it is for a user.
        pipe: true,
        // Without WebGL, xterm.js draws text as HTML, which the tests can read.
        args: ["--disable-3d-apis"],
    });
    await openPanel();
});

afterEach(async () => {
    await browser?.close();
    browser = undefined;
    // The host still writes to the home folder while it ends its sessions.
    await waitFor("the native host to exit", () => countHosts() === 0);
    fs.rmSync(home, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
});

test("runs a typed command in one native host", async () => {
    await run("echo $((40 + 2))");
    await waitForLine("42");
    assert.equal(countHosts(), 1);
});

test("closing a tab ends its shell and focuses the other tab", async () => {
    const first = await shellPid("first");
    await openTab();
    const second = await shellPid("second");
    assert.notEqual(second, first);

    await panel.click(".at-tabs__tab--active .at-tabs__close");
    await waitForTabs(1);
    await waitFor("the closed tab's shell to exit", () => !isRunning(second));
    await waitForLine(`first=${first}`);
    assert.equal(await shellPid("remaining"), first);
});

test("reloading the panel keeps the session", async () => {
    await run("KEPT=yes; echo before");
    await waitForLine("before");

    await panel.reload();
    await waitForTabs(1);
    await waitForLine("before");
    await run("echo kept=$KEPT");
    await waitForLine("kept=yes");
});

test("Ctrl+Space reaches the program", async () => {
    await run("echo ready; stty raw -echo; dd bs=1 count=1 2>/dev/null | od -An -tx1 | tr -d ' '; stty sane");
    await waitForLine("ready");
    await panel.keyboard.down("Control");
    await panel.keyboard.press("Space");
    await panel.keyboard.up("Control");
    await waitForLine("00");
});

test("saved settings persist and apply to new terminals", async () => {
    const options = await browser.newPage();
    options.setDefaultTimeout(TIMEOUT_MS);
    const waitForStatus = (text) => waitFor(`settings status "${text}"`, async () =>
        (await options.$eval("#status", (el) => el.textContent)).startsWith(text));

    await options.goto(`chrome-extension://${extension.id}/options.html`);
    await waitForStatus("Loaded.");
    await options.locator("#env").fill("GREETING=hello");
    await options.click("button[type=submit]");
    await waitForStatus("Saved.");
    await options.reload();
    await waitForStatus("Loaded.");
    assert.equal(await options.$eval("#env", (el) => el.value), "GREETING=hello");
    addClaude("exit");
    await options.click("#run-doctor");
    await waitForStatus("Ready.");
    await options.close();

    await openTab();
    await run("echo greeting=$GREETING");
    await waitForLine("greeting=hello");
});

test("saving settings keeps arguments with spaces and can reset the shell", async () => {
    const configFile = path.join(home, ".config/agent-terminal/config.json");
    const config = JSON.parse(fs.readFileSync(configFile, "utf8"));
    const args = ["-c", "echo 'two words'; exec sh"];
    fs.writeFileSync(configFile, JSON.stringify({ ...config, command: "/bin/bash", args }));

    const options = await browser.newPage();
    options.setDefaultTimeout(TIMEOUT_MS);
    await options.goto(`chrome-extension://${extension.id}/options.html`);
    await options.waitForSelector("#status ::-p-text(Loaded.)");
    await options.locator("#command").fill("");
    await options.click("button[type=submit]");
    await options.waitForSelector("#status ::-p-text(Saved.)");

    const saved = () => JSON.parse(fs.readFileSync(configFile, "utf8"));
    assert.deepEqual(saved().args, args);
    assert.equal(saved().command, "");

    // Change the arguments and change them back, without a reload.
    for (const value of ["-l", args.join(" ")]) {
        await options.locator("#args").fill(value);
        await options.click("button[type=submit]");
        await options.waitForSelector("#status ::-p-text(Saved.)");
        assert.equal(saved().args.join(" "), value);
    }
});

test("the menu starts an agent, and a shell follows when it exits", async () => {
    addClaude("echo agent ready\nexec sleep 60");

    await panel.click(".at-launcher__chevron");
    await panel.locator(".at-launcher__item ::-p-text(Claude)").click();
    await waitForTabs(2);
    await waitForLine("agent ready");

    await panel.keyboard.down("Control");
    await panel.keyboard.press("c");
    await panel.keyboard.up("Control");
    await run("echo back in the shell");
    await waitForLine("back in the shell");
    await waitForTabs(2);
});

test("agent-browser controls the live tab and exits with Chrome", async () => {
    const [page] = await browser.pages();
    await page.setContent(`<button onclick="document.title = 'clicked'">Buy</button>`);

    // The session starts in its own blank tab, so pick the page's tab first.
    await run("agent-browser tab t2 && agent-browser click button; echo exit=$?");
    await waitForLine("exit=0");
    assert.equal(await page.title(), "clicked");

    const [pidFile] = fs.globSync(path.join(home, ".agent-browser/*.pid"));
    const pid = Number(fs.readFileSync(pidFile, "utf8"));
    assert.ok(isRunning(pid));
    await browser.close();
    await waitFor("agent-browser to exit", () => !isRunning(pid));
});

test("each terminal controls its own Chrome tab", async () => {
    // Chrome focuses the new page, so click the terminal before typing again.
    await run(`agent-browser open ${site}/first; echo exit=$?`);
    await waitForLine("exit=0");
    await panel.click(".xterm-screen");
    await openTab();
    await run(`agent-browser open ${site}/second; echo exit=$?`);
    await waitForLine("exit=0");

    await panel.click(".at-tabs__tab:not(.at-tabs__tab--active)");
    await waitFor("the first terminal", async () => (await screenLines()).includes("previous tab"));
    await run("agent-browser get url");
    await waitForLine(`${site}/first`);
});

test("agents that start at the same time get separate tabs", async () => {
    // The parentheses keep the shell's messages about background jobs out of the output.
    const agents = (command) =>
        `(for i in 1 2 3 4; do AGENT_BROWSER_SESSION=agent$i agent-browser ${command} & done; wait)`;
    await run(`${agents(`open ${site}/$i >/dev/null`)}; ${agents("get url")}; ${agents("close >/dev/null")}; echo done`);
    await waitForLine("done");
    for (const i of [1, 2, 3, 4]) {
        await waitForLine(`${site}/${i}`);
    }
});

test("an agent works next to a tab that Chrome does not let it control", async () => {
    // Password managers can add frames like this one.
    const other = path.join(home, "other-extension");
    fs.mkdirSync(other);
    fs.writeFileSync(path.join(other, "manifest.json"), JSON.stringify({
        manifest_version: 3,
        name: "Other",
        version: "1",
        web_accessible_resources: [{ resources: ["frame.html"], matches: ["<all_urls>"] }],
    }));
    fs.writeFileSync(path.join(other, "frame.html"), "frame");
    const id = await browser.installExtension(other);
    const page = await browser.newPage();
    await page.goto(site);
    await page.setContent(`<iframe src="chrome-extension://${id}/frame.html"></iframe>`);

    await panel.click(".xterm-screen");
    await run(`agent-browser open ${site}/first; echo exit=$?`);
    await waitForLine("exit=0");
});

test("an agent can click in a background tab that the user opened later", async () => {
    await run(`agent-browser open ${site}/first; echo exit=$?`);
    await waitForLine("exit=0");

    // t1 is the agent's own tab and t2 is Chrome's first tab.
    const page = await browser.newPage();
    await page.goto(`${site}/later`);
    await panel.click(".xterm-screen");
    await run("clear; agent-browser tab t3; echo switched=$?");
    await waitForLine("switched=0");

    await (await browser.newPage()).goto(site);
    await panel.click(".xterm-screen");
    const start = Date.now();
    await run("agent-browser click button; echo clicked=$?");
    await waitForLine("clicked=0");
    assert.equal(await page.title(), "clicked");
    assert.ok(Date.now() - start < 3000, "the click was slow");
});

test("closing the agent's tab does not move the agent into the user's tab", async () => {
    const [page] = await browser.pages();
    await page.goto(`${site}/user`);
    await run(`agent-browser open ${site}/agent; echo exit=$?`);
    await waitForLine("exit=0");

    const agentPage = (await browser.pages()).find((p) => p.url() === `${site}/agent`);
    await agentPage.close();
    await panel.click(".xterm-screen");
    await run(`clear; agent-browser open ${site}/next; echo closed=$?`);
    await waitForLine("closed=1");
    assert.equal(page.url(), `${site}/user`);

    await run(`agent-browser tab new ${site}/next; echo new=$?`);
    await waitForLine("new=0");
});

test("Cancel in Chrome's warning bar stops the agent until a new terminal opens", async () => {
    await run(`agent-browser open ${site}/first; echo exit=$?`);
    await waitForLine("exit=0");

    // No test can click the warning bar, so do what Chrome does after a click.
    const worker = await browser.waitForTarget((t) => t.type() === "service_worker").then((t) => t.worker());
    await worker.evaluate(async () => {
        for (const { attached, tabId } of await chrome.debugger.getTargets()) {
            if (attached && tabId) {
                await chrome.debugger.detach({ tabId });
                chrome.debugger.onDetach.dispatch({ tabId }, "canceled_by_user");
            }
        }
    });
    await panel.click(".xterm-screen");
    await run("agent-browser get url 2>&1 | grep -o 'The user stopped browser control'");
    await waitForLine("The user stopped browser control");

    await openTab();
    await run(`agent-browser open ${site}/second; echo exit=$?`);
    await waitForLine("exit=0");
});

function addClaude(script) {
    fs.mkdirSync(path.join(home, "bin"));
    fs.writeFileSync(path.join(home, "bin/claude"), `#!/bin/sh\n${script}\n`, { mode: 0o755 });
}

async function openPanel() {
    [extension] = (await browser.extensions()).values();
    const target = await browser.waitForTarget((t) => t.type() === "service_worker", { timeout: TIMEOUT_MS });
    const worker = await target.worker();
    // Until the extension has set this, clicking its icon does nothing.
    await waitFor("the toolbar icon to open the panel", () => worker.evaluate(async () =>
        (await chrome.sidePanel.getPanelBehavior()).openPanelOnActionClick));

    const [page] = await browser.pages();
    await page.triggerExtensionAction(extension);
    const panelTarget = await browser.waitForTarget((t) => t.url().endsWith("/sidepanel.html"), { timeout: TIMEOUT_MS });
    panel = await panelTarget.asPage();
    panel.setDefaultTimeout(TIMEOUT_MS);
    await waitForTabs(1);
    await waitForPrompt();
}

async function openTab() {
    const count = (await panel.$$(".at-tabs__tab")).length;
    // Mark the current screen, so that the new tab's empty screen is recognizable.
    await run("echo previous tab");
    await waitForLine("previous tab");
    await panel.click(".at-launcher__primary");
    await waitForTabs(count + 1);
    await waitFor("the new tab's screen", async () => !(await screenLines()).includes("previous tab"));
    await waitForPrompt();
}

/** Types a command. It never clicks the terminal, so the panel must focus it. */
async function run(command) {
    await panel.waitForSelector(".xterm-helper-textarea:focus");
    await panel.keyboard.type(command);
    await panel.keyboard.press("Enter");
}

async function shellPid(label) {
    await run(`echo ${label}=$$`);
    const pattern = new RegExp(`^${label}=(\\d+)$`);
    return waitFor(`the ${label} shell's process id`, async () => {
        const match = (await screenLines()).map((line) => line.match(pattern)).find(Boolean);
        return match && Number(match[1]);
    });
}

async function screenLines() {
    return panel.$$eval(".xterm-rows > div", (rows) =>
        rows.map((row) => row.textContent.replaceAll("\u00a0", " ").trimEnd()));
}

function waitForLine(text) {
    return waitFor(`the line "${text}"`, async () => (await screenLines()).includes(text));
}

function waitForPrompt() {
    return waitFor("a shell prompt", async () => (await screenLines()).some(Boolean));
}

function waitForTabs(count) {
    return waitFor(`${count} tab(s)`, async () => (await panel.$$(".at-tabs__tab")).length === count);
}

async function waitFor(what, check) {
    const deadline = Date.now() + TIMEOUT_MS;
    while (Date.now() < deadline) {
        const result = await check();
        if (result) {
            return result;
        }
        await sleep(20);
    }
    throw new Error(`Timed out waiting for ${what}`);
}

function countHosts() {
    const commands = execFileSync("ps", ["-axww", "-o", "command="], { encoding: "utf8" }).split("\n");
    return commands.filter((command) => command.startsWith(`${bin} chrome-extension://`)).length;
}

function isRunning(pid) {
    try {
        process.kill(pid, 0);
        return true;
    } catch {
        return false;
    }
}
