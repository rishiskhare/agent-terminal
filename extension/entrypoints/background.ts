import { createDebugger } from "~/entrypoints/shared/debugger"
import { JSONRPCResponse, RequestDestroyTTY } from "~/entrypoints/shared/rpc"
import { WindowTabState, windowStateKey } from "~/entrypoints/shared/windowTabs"
import { type Browser } from 'wxt/browser';

export default defineBackground(() => {
  // Holds the connection attempt, so that concurrent callers share one host.
  let nativePort: Promise<Browser.runtime.Port | null> | null = null;

  let sendToAgentBrowser: (client: string, message: object) => void = () => {};
  const tabDebugger = createDebugger((client, message) => sendToAgentBrowser(client, message));

  function getNativePort(): Promise<Browser.runtime.Port | null> {
    nativePort ??= connectNativePort();
    return nativePort;
  }

  function connectNativePort(): Promise<Browser.runtime.Port | null> {
    const port = browser.runtime.connectNative("com.agentterminal.native");
    sendToAgentBrowser = (client, message) => port.postMessage({
      jsonrpc: "2.0",
      method: "browser.message",
      params: { client, message },
    });
    port.onMessage.addListener(({ method, params }) => {
      if (method === "browser.message") {
        void tabDebugger.onMessage(params.terminal, params.client, params.message);
      } else if (method === "browser.close") {
        tabDebugger.onClose(params.client);
      }
    });

    return new Promise((resolve) => {
      port.onDisconnect.addListener(() => {
        console.warn("Native host disconnected:", browser.runtime.lastError?.message);
        sendToAgentBrowser = () => {};
        tabDebugger.closeAll();
        nativePort = null;
        resolve(null);
      });

      // A missing host disconnects almost instantly, so a port that is still
      // open after 100ms is connected.
      setTimeout(() => resolve(port), 100);
    });
  }

  browser.runtime.onInstalled.addListener(async () => {
    browser.sidePanel?.setPanelBehavior({ openPanelOnActionClick: true });
    await getNativePort();
  });

  // Ensure panel-on-click is set even if the extension was already installed.
  browser.sidePanel?.setPanelBehavior({ openPanelOnActionClick: true });

  // Panel close survives; closing the Chrome window ends that window's terminal.
  browser.windows.onRemoved.addListener((windowId) => {
    void destroyWindowSession(windowId);
  });

  async function destroyTTYViaNative(nativePort: Browser.runtime.Port, ttyId: string) {
    const requestId = crypto.randomUUID();
    const msg: RequestDestroyTTY = {
      jsonrpc: "2.0",
      id: requestId,
      method: "tty.destroy",
      params: { id: ttyId },
    };

    await new Promise<void>((resolve) => {
      const listener = (res: unknown) => {
        if (!isJsonRpcResponse(res) || res.id !== requestId) {
          return;
        }
        nativePort.onMessage.removeListener(listener);
        resolve();
      };
      nativePort.onMessage.addListener(listener);
      try {
        nativePort.postMessage(msg);
      } catch {
        nativePort.onMessage.removeListener(listener);
        resolve();
        return;
      }
      setTimeout(() => {
        nativePort.onMessage.removeListener(listener);
        resolve();
      }, 2000);
    });
  }

  async function destroyWindowSession(windowId: number) {
    const wKey = windowStateKey(windowId);
    const stored = await browser.storage.session.get(wKey);
    const state = stored[wKey] as WindowTabState | undefined;

    const ids = new Set<string>();
    if (state?.tabs && Array.isArray(state.tabs)) {
      for (const id of state.tabs) {
        if (typeof id === "string" && id) {
          ids.add(id);
        }
      }
    }

    await browser.storage.session.remove(wKey);

    if (ids.size === 0) {
      return;
    }

    const nativePort = await getNativePort();
    if (!nativePort) {
      return;
    }

    for (const ttyId of ids) {
      await destroyTTYViaNative(nativePort, ttyId);
    }
  }

  browser.runtime.onMessage.addListener((msg, sender, sendResponse) => {
    if (sender.id !== browser.runtime.id) {
      console.warn("Received message from unknown sender:", sender.id);
      return false; // Ignore messages from unknown senders
    }

    getNativePort().then((nativePort) => {
      if (!nativePort) {
        return sendResponse({
          jsonrpc: "2.0",
          id: msg.id || crypto.randomUUID(),
          error: {
            code: -32001,
            message: "Native host is not connected",
          }
        });
      }

      // The host does not reply to messages without an id.
      if (!msg.id) {
        nativePort.postMessage(msg);
        return sendResponse();
      }

      const listener = (res: unknown) => {
        if (typeof res !== "object" || res === null) {
          return;
        }

        if (!isJsonRpcResponse(res)) {
          return;
        }

        if (res.id !== msg.id) {
          return;
        }

        nativePort.onMessage.removeListener(listener);
        sendResponse(res);
      }

      nativePort.onMessage.addListener(listener)
      nativePort.postMessage(msg);
    })


    return true
  })

  const isJsonRpcResponse = (message: unknown): message is JSONRPCResponse => {
    if (typeof message !== "object" || message === null) {
      return false;
    }

    if (!("jsonrpc" in message) || message.jsonrpc !== "2.0") {
      return false;
    }

    if (!("id" in message) || typeof message.id !== "string") {
      return false;
    }

    if ("result" in message && (typeof message.result !== "object" || message.result === null)) {
      return false;
    }

    if ("error" in message && (typeof message.error !== "object" || message.error === null)) {
      return false;
    }

    return true;
  }
});
