import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import wails from "@wailsio/runtime/plugins/vite";
import { defineConfig } from "vitest/config";

export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  // The Wails plugin fails without generated bindings, which component tests do not need.
  plugins: [svelte(), tailwindcss(), process.env.VITEST ? undefined : wails("./bindings")],
  // Vitest resolves Svelte to its server build by default, which cannot mount components.
  resolve: { conditions: process.env.VITEST ? ["browser"] : undefined },
  test: { environment: "jsdom" },
});
