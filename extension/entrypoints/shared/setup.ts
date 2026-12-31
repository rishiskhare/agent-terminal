const DOWNLOAD_URL = "https://github.com/rishiskhare/agent-terminal/releases/latest/download";
const onWindows = navigator.userAgent.includes("Windows");
const SETUP_COMMAND = onWindows
    ? `irm ${DOWNLOAD_URL}/install.ps1 | iex`
    : `curl -fsSL ${DOWNLOAD_URL}/install.sh | sh`;

/** Minimal native-host disconnect screen: error + install steps + Retry. */
export function renderSetupScreen(errorMessage?: string): HTMLElement {
    const root = document.createElement("div");
    root.className = "at-setup";
    root.innerHTML = `
      <h1 class="at-setup__title">Native host not connected</h1>
      ${errorMessage ? `<p class="at-setup__error">${escapeHtml(errorMessage)}</p>` : ""}
      <p>Run this in ${onWindows ? "PowerShell" : "your terminal"}, then click Retry:</p>
      <pre class="at-setup__commands"><code>${escapeHtml(SETUP_COMMAND)}</code></pre>
      <button type="button" class="at-btn at-btn--primary" data-action="retry">Retry</button>
    `;

    root.querySelector('[data-action="retry"]')?.addEventListener("click", () => {
        location.reload();
    });

    return root;
}

function escapeHtml(value: string): string {
    return value
        .replaceAll("&", "&amp;")
        .replaceAll("<", "&lt;")
        .replaceAll(">", "&gt;")
        .replaceAll('"', "&quot;");
}
