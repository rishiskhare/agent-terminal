// Lets agent-browser control Chrome's tabs through chrome.debugger. It speaks the
// Chrome DevTools Protocol, so agent-browser uses it like a normal Chrome. This
// file answers the commands about the browser and its tabs, and passes the
// commands about a page on to Chrome.
// See https://developer.chrome.com/docs/extensions/reference/api/debugger

type Params = Record<string, any>;
type Command = { id: number; method: string; params?: Params; sessionId?: string };
type Target = { id: string; tabId: number; title: string; url: string };

/** One connected agent-browser. */
type Client = {
    id: string;
    terminal: string;
    /** The tabs that it opened. Other clients cannot see them. */
    ownTabs: Set<number>;
    /** The tab of each session that this file made for it. */
    sessions: Map<string, number>;
    /** The tab of each session that Chrome made, for example for an iframe. */
    childSessions: Map<string, number>;
    /** Whether it wants to hear about tabs that open, change or close. */
    discovers: boolean;
};

const CANCELLED = "The user stopped browser control in Chrome. Do not retry. "
    + "To continue, the user must open a new terminal in the side panel.";

export function createDebugger(send: (client: string, message: object) => void) {
    const clients = new Map<string, Client>();
    const cancelledTerminals = new Set<string>();
    /** Attached tabs. Holds the attempt, so that concurrent callers share it. */
    const attached = new Map<number, Promise<void>>();
    /** Remembers the target of each tab, because a closed tab has none. */
    const targetIds = new Map<number, string>();

    async function listTargets(): Promise<Target[]> {
        const targets: Target[] = [];
        for (const { type, id, tabId, title, url } of await browser.debugger.getTargets()) {
            // Extensions cannot control Chrome's own pages.
            if (type === "page" && tabId !== undefined && !/^(chrome|devtools|chrome-extension):/.test(url)) {
                targets.push({ id, tabId, title, url });
                targetIds.set(tabId, id);
            }
        }
        return targets;
    }

    async function getTarget(targetId: string): Promise<Target> {
        const target = (await listTargets()).find((t) => t.id === targetId);
        if (!target) {
            throw new Error("No target with given id found");
        }
        return target;
    }

    function canSee(client: Client, tabId: number): boolean {
        return client.ownTabs.has(tabId) || ![...clients.values()].some((c) => c.ownTabs.has(tabId));
    }

    function targetInfo(target: Target, openerId?: string) {
        const { id, title, url } = target;
        return { targetId: id, type: "page", title, url, attached: attached.has(target.tabId), canAccessOpener: false, openerId };
    }

    async function openTab(client: Client, url: string, active: boolean): Promise<Target> {
        const { id } = await browser.tabs.create({ url, active });
        client.ownTabs.add(id!);
        const target = (await listTargets()).find((t) => t.tabId === id);
        if (!target) {
            throw new Error("The new tab closed");
        }
        return target;
    }

    async function attach(tabId: number) {
        if (!attached.has(tabId)) {
            attached.set(tabId, browser.debugger.attach({ tabId }, "1.3"));
        }
        try {
            await attached.get(tabId);
        } catch (error) {
            attached.delete(tabId);
            throw error;
        }
    }

    async function detachIfUnused(tabId: number) {
        const used = [...clients.values()].some((c) => [...c.sessions.values()].includes(tabId));
        if (!used && attached.delete(tabId)) {
            await browser.debugger.detach({ tabId }).catch(() => {}); // The tab may be closed.
        }
    }

    async function runBrowserCommand(client: Client, method: string, params: Params): Promise<object> {
        switch (method) {
            case "Browser.getVersion": {
                // The user agent has only the major version, and agent-browser would
                // warn that such a Chrome is out of date.
                const { fullVersionList } = await (navigator as any).userAgentData.getHighEntropyValues(["fullVersionList"]);
                const { version } = fullVersionList.find((b: { brand: string }) => b.brand === "Chromium");
                return { protocolVersion: "1.3", product: `Chrome/${version}`, revision: "", userAgent: navigator.userAgent, jsVersion: "" };
            }
            case "Target.setDiscoverTargets":
                client.discovers = params.discover;
                return {};
            case "Target.setAutoAttach":
                return {}; // Every client attaches to its tabs itself.
            case "Target.getTargets": {
                // agent-browser starts in the first tab, so give it a new one.
                if (client.ownTabs.size === 0) {
                    await openTab(client, "about:blank", true);
                }
                const targets = (await listTargets()).filter((t) => canSee(client, t.tabId));
                targets.sort((a, b) => Number(client.ownTabs.has(b.tabId)) - Number(client.ownTabs.has(a.tabId)));
                return { targetInfos: targets.map((t) => targetInfo(t)) };
            }
            case "Target.getTargetInfo":
                return { targetInfo: targetInfo(await getTarget(params.targetId)) };
            case "Target.createTarget":
                return { targetId: (await openTab(client, params.url || "about:blank", !params.background)).id };
            case "Target.attachToTarget": {
                const { tabId } = await getTarget(params.targetId);
                if (!canSee(client, tabId)) {
                    throw new Error("This tab belongs to another agent");
                }
                await attach(tabId);
                if (!clients.has(client.id)) { // It left in the meantime.
                    await detachIfUnused(tabId);
                    throw new Error("The client disconnected");
                }
                const sessionId = crypto.randomUUID();
                client.sessions.set(sessionId, tabId);
                return { sessionId };
            }
            case "Target.detachFromTarget": {
                const tabId = client.sessions.get(params.sessionId);
                if (tabId !== undefined) {
                    client.sessions.delete(params.sessionId);
                    await detachIfUnused(tabId);
                }
                return {};
            }
            case "Target.activateTarget":
                await browser.tabs.update((await getTarget(params.targetId)).tabId, { active: true });
                return {};
            case "Target.closeTarget":
                await browser.tabs.remove((await getTarget(params.targetId)).tabId);
                return { success: true };
            default:
                throw new Error(`'${method}' wasn't found`);
        }
    }

    async function run(client: Client, { method, params = {}, sessionId }: Command): Promise<object> {
        if (cancelledTerminals.has(client.terminal)) {
            throw new Error(CANCELLED);
        }
        if (!sessionId) {
            return runBrowserCommand(client, method, params);
        }
        const tabId = client.sessions.get(sessionId);
        if (tabId !== undefined) {
            return await browser.debugger.sendCommand({ tabId }, method, params) ?? {};
        }
        const parentTabId = client.childSessions.get(sessionId);
        if (parentTabId !== undefined) {
            return await browser.debugger.sendCommand({ tabId: parentTabId, sessionId }, method, params) ?? {};
        }
        throw new Error("Session with given id not found");
    }

    browser.debugger.onEvent.addListener(({ tabId, sessionId: childSession }, method, params) => {
        for (const client of clients.values()) {
            for (const [session, sessionTab] of client.sessions) {
                if (sessionTab !== tabId) {
                    continue;
                }
                if (method === "Target.attachedToTarget") {
                    client.childSessions.set((params as Params).sessionId, tabId);
                }
                send(client.id, { method, params: params ?? {}, sessionId: childSession ?? session });
                if (childSession) {
                    break; // Chrome's session id is the same for all of them.
                }
            }
        }
    });

    browser.debugger.onDetach.addListener(({ tabId }, reason) => {
        attached.delete(tabId!);
        for (const client of clients.values()) {
            for (const [sessionId, sessionTab] of client.sessions) {
                if (sessionTab !== tabId) {
                    continue;
                }
                client.sessions.delete(sessionId);
                if (reason === "canceled_by_user") {
                    // The next command gets the reason. After a detached event,
                    // agent-browser would show its own error instead.
                    cancelledTerminals.add(client.terminal);
                } else {
                    send(client.id, { method: "Target.detachedFromTarget", params: { sessionId, targetId: targetIds.get(tabId) } });
                }
            }
        }
    });

    browser.tabs.onCreated.addListener(async ({ id, openerTabId }) => {
        // A page that a client controls opened this tab, for example with a link.
        const openers = [...clients.values()].filter((c) => [...c.sessions.values()].includes(openerTabId!));
        if (openers.length === 0) {
            return;
        }
        openers.forEach((client) => client.ownTabs.add(id!));
        const target = (await listTargets()).find((t) => t.tabId === id);
        for (const client of target ? openers : []) {
            if (client.discovers) {
                send(client.id, { method: "Target.targetCreated", params: { targetInfo: targetInfo(target!, targetIds.get(openerTabId!)) } });
            }
        }
    });

    browser.tabs.onUpdated.addListener(async (tabId, { status, title }) => {
        if (clients.size === 0 || (!status && !title)) {
            return;
        }
        const target = (await listTargets()).find((t) => t.tabId === tabId);
        for (const client of target ? clients.values() : []) {
            if (client.discovers && canSee(client, tabId)) {
                send(client.id, { method: "Target.targetInfoChanged", params: { targetInfo: targetInfo(target!) } });
            }
        }
    });

    browser.tabs.onRemoved.addListener((tabId) => {
        const targetId = targetIds.get(tabId);
        targetIds.delete(tabId);
        for (const client of clients.values()) {
            if (client.discovers && targetId && canSee(client, tabId)) {
                send(client.id, { method: "Target.targetDestroyed", params: { targetId } });
            }
            client.ownTabs.delete(tabId);
        }
    });

    return {
        async onMessage(terminal: string, id: string, command: Command) {
            let client = clients.get(id);
            if (!client) {
                client = { id, terminal, ownTabs: new Set(), sessions: new Map(), childSessions: new Map(), discovers: false };
                clients.set(id, client);
            }
            const { id: commandId, sessionId } = command;
            try {
                const result = await run(client, command);
                send(id, { id: commandId, sessionId, result });
            } catch (error) {
                send(id, { id: commandId, sessionId, error: protocolError(error) });
            }
        },

        /** Forgets a client. The tabs that it opened stay open for the user. */
        onClose(id: string) {
            const tabIds = new Set(clients.get(id)?.sessions.values());
            clients.delete(id);
            tabIds.forEach((tabId) => void detachIfUnused(tabId));
        },

        closeAll() {
            [...clients.keys()].forEach(this.onClose);
        },
    };
}

/** Chrome puts the protocol's own error, as JSON, in the message. */
function protocolError(error: unknown): { code: number; message: string } {
    const message = error instanceof Error ? error.message : String(error);
    try {
        const { code, message: text } = JSON.parse(message);
        return { code: code ?? -32000, message: text ?? message };
    } catch {
        return { code: -32000, message };
    }
}
