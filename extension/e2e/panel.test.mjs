// Drives the built extension in Google Chrome's real side panel, as a user would.
// Each test gets its own home folder, install and Chrome profile.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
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

let binDir, bin, home, browser, extension, panel;

before(() => {
    binDir = fs.mkdtempSync(path.join(os.tmpdir(), "agent-terminal-bin-"));
    bin = path.join(binDir, "agent-terminal");
    execFileSync("go", ["build", "-o", bin, "."], { cwd: repoDir, stdio: "inherit" });
});

after(() => fs.rmSync(binDir, { recursive: true, force: true }));

beforeEach(async () => {
    // macOS's own temporary folder is too long a path for agent-browser's socket.
    home = fs.mkdtempSync("/tmp/agent-terminal-home-");
    const env = { PATH: `${home}/bin:${process.env.PATH}`, HOME: home, SHELL: "/bin/sh" };
    const installDir = path.join(home, chromeDir);
    fs.mkdirSync(installDir, { recursive: true });
    execFileSync(bin, ["install"], { env, stdio: "pipe" });

    // Chrome refuses automation in its default profile folder, so use another
    // one. Link the native host into it, and its debugging port file back out to
    // where Agent Terminal looks for it.
    const profile = path.join(home, "profile");
    fs.mkdirSync(profile);
    fs.symlinkSync(path.join(installDir, "NativeMessagingHosts"), path.join(profile, "NativeMessagingHosts"));
    fs.symlinkSync(path.join(profile, "DevToolsActivePort"), path.join(installDir, "DevToolsActivePort"));

    browser = await puppeteer.launch({
        channel: "chrome",
        userDataDir: profile,
        env,
        enableExtensions: [extensionDir],
        // Puppeteer uses the pipe, which leaves the debugging port to agent-browser.
        pipe: true,
        // Without WebGL, xterm.js draws text as HTML, which the tests can read.
        args: ["--remote-debugging-port=0", "--disable-3d-apis"],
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
    // The test's home folder has no Chrome settings file for the doctor to read.
    await options.click("#run-doctor");
    await waitForStatus("Chrome remote debugging: ");
    await options.close();

    await openTab();
    await run("echo greeting=$GREETING");
    await waitForLine("greeting=hello");
});

test("the menu starts an agent, and a shell follows when it exits", async () => {
    fs.mkdirSync(path.join(home, "bin"));
    fs.writeFileSync(path.join(home, "bin/claude"), "#!/bin/sh\necho agent ready\nexec sleep 60\n", { mode: 0o755 });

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
    await run("agent-browser tab t1 && agent-browser click button; echo exit=$?");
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
    await run("agent-browser open data:,first; echo exit=$?");
    await waitForLine("exit=0");
    await panel.click(".xterm-screen");
    await openTab();
    await run("agent-browser open data:,second; echo exit=$?");
    await waitForLine("exit=0");

    await panel.click(".at-tabs__tab:not(.at-tabs__tab--active)");
    await waitFor("the first terminal", async () => (await screenLines()).includes("previous tab"));
    await run("agent-browser get url");
    await waitForLine("data:,first");
});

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
