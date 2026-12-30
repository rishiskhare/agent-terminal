import { defineConfig } from 'wxt';

// See https://wxt.dev/api/config.html
export default defineConfig({
    outDir: "dist",
    manifest: ({ browser }) => ({
        key: browser == "chrome" ? "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAlT6IZrhsX6Y4GNar3eVY7gDmH1mujxci6QeeaiFMvz4TrJ1VSCy4eCBC3XLBnmN4Evi//pgG8XeW9Ock4aZhLr/zQboQ8uuqv2V/MvHYRZqirghYnVIPZ8FaMiYIwCPpG/dB+PsYlpsxtb0vDEfa0RYt7uUAERBhOCIX/j47TdiuUpvARKZaoPSFZCUdgq7n4XcEv0sZtjhuXR2tD7rgqmZgu6FGlO4CvshdWcXHMmiZWssfYcHUGeJP/Zbcs0tqwk7LstT80zGtVSUu1ey7CQxKZTAaNZVglyye2rSECR52UzTIeHI92gZjsFl7tENs3Hs+lY3ReVJGhhF3ksTn0QIDAQAB" : undefined,
        name: "Agent Terminal",
        description: "An integrated terminal for your agent in your browser",
        version: process.env.MANIFEST_VERSION || "0.0.0",
        permissions: [
            "nativeMessaging",
            "sidePanel",
            "storage"
        ],
        action: { default_title: "Agent Terminal" },
        side_panel: {
            default_path: "sidepanel.html",
        },
        options_ui: {
            page: "options.html",
            open_in_tab: true,
        },
        browser_specific_settings: browser == "firefox" ? {
            gecko: {
                id: "agent-terminal@agent-terminal.local"
            }
        } : undefined,
    })
});
