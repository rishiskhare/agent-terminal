import {
    RequestConfigGet,
    RequestConfigSet,
    RequestDoctorRun,
    ResponseConfigGet,
    ResponseConfigSet,
    ResponseDoctorRun,
} from "./rpc";

const form = document.getElementById("settings-form") as HTMLFormElement;
const statusEl = document.getElementById("status") as HTMLDivElement;
const configPathEl = document.getElementById("config-path") as HTMLParagraphElement;
const commandEl = document.getElementById("command") as HTMLInputElement;
const argsEl = document.getElementById("args") as HTMLInputElement;
const themeEl = document.getElementById("theme") as HTMLSelectElement;
const fontSizeEl = document.getElementById("fontSize") as HTMLInputElement;
const envEl = document.getElementById("env") as HTMLTextAreaElement;

let savedArgs = "";

function setStatus(message: string, kind: "ok" | "error" | "" = "") {
    statusEl.hidden = !message;
    statusEl.textContent = message;
    statusEl.className = "at-status" + (kind ? ` at-status--${kind}` : "");
}

function envToText(env: unknown): string {
    if (!env || typeof env !== "object") {
        return "";
    }
    return Object.entries(env as Record<string, unknown>)
        .map(([k, v]) => `${k}=${String(v ?? "")}`)
        .join("\n");
}

function textToEnv(text: string): Record<string, string> {
    const out: Record<string, string> = {};
    for (const line of text.split("\n")) {
        const trimmed = line.trim();
        if (!trimmed || trimmed.startsWith("#")) {
            continue;
        }
        const eq = trimmed.indexOf("=");
        if (eq <= 0) {
            continue;
        }
        out[trimmed.slice(0, eq)] = trimmed.slice(eq + 1);
    }
    return out;
}

function fillSelect(select: HTMLSelectElement, values: string[], selected?: string) {
    select.innerHTML = "";
    for (const value of values) {
        const opt = document.createElement("option");
        opt.value = value;
        opt.textContent = value;
        select.appendChild(opt);
    }
    if (selected !== undefined && values.includes(selected)) {
        select.value = selected;
    } else if (values.length > 0) {
        select.value = values[0];
    }
}

function parseArgs(raw: string): string[] {
    return raw
        .trim()
        .split(/\s+/)
        .filter(Boolean);
}

function clampFontSize(raw: unknown): number {
    const n = typeof raw === "number" ? raw : Number(raw);
    if (!Number.isFinite(n)) {
        return 13;
    }
    return Math.min(28, Math.max(10, Math.round(n)));
}

async function load() {
    setStatus("Loading…");
    const resp = await browser.runtime.sendMessage<RequestConfigGet, ResponseConfigGet>({
        jsonrpc: "2.0",
        id: crypto.randomUUID(),
        method: "config.get",
        params: undefined,
    });

    if ("error" in resp) {
        setStatus(resp.error.message, "error");
        return;
    }

    const { config, themes, path } = resp.result;
    configPathEl.textContent = path;

    const themeList = themes?.length ? themes : ["Tomorrow Night"];
    fillSelect(themeEl, themeList, String(config.theme ?? "Tomorrow Night"));

    commandEl.value = String(config.command ?? "");
    const args = Array.isArray(config.args) ? (config.args as string[]) : [];
    savedArgs = argsEl.value = args.join(" ");

    const xterm = (config.xterm && typeof config.xterm === "object")
        ? config.xterm as Record<string, unknown>
        : {};
    fontSizeEl.value = String(clampFontSize(xterm.fontSize ?? 13));
    envEl.value = envToText(config.env);
    setStatus("Loaded.", "ok");
}

async function save(event: Event) {
    event.preventDefault();
    setStatus("Saving…");

    const args = argsEl.value;
    const config: Record<string, unknown> = {
        command: commandEl.value.trim(), // Empty means the default shell.
        // The field cannot show which spaces are part of an argument, so save the
        // arguments only if the user changed them.
        ...(args !== savedArgs && { args: parseArgs(args) }),
        theme: themeEl.value,
        env: textToEnv(envEl.value),
        xterm: {
            fontSize: clampFontSize(fontSizeEl.value),
        },
    };

    const resp = await browser.runtime.sendMessage<RequestConfigSet, ResponseConfigSet>({
        jsonrpc: "2.0",
        id: crypto.randomUUID(),
        method: "config.set",
        params: { config },
    });

    if ("error" in resp) {
        setStatus(resp.error.message, "error");
        return;
    }

    savedArgs = args;
    setStatus("Saved. Open a new side-panel session to apply.", "ok");
}

async function runDoctor() {
    setStatus("Running doctor…");
    const resp = await browser.runtime.sendMessage<RequestDoctorRun, ResponseDoctorRun>({
        jsonrpc: "2.0",
        id: crypto.randomUUID(),
        method: "doctor.run",
        params: undefined,
    });
    if ("error" in resp) {
        setStatus(resp.error.message, "error");
        return;
    }
    setStatus(resp.result.message, resp.result.ok ? "ok" : "error");
}

form.addEventListener("submit", (e) => void save(e));
document.getElementById("run-doctor")?.addEventListener("click", () => void runDoctor());

void load();
