import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// The API of the local stack, for `make web-dev`. The browser sees one site, as
// it does when api serves the built app.
const api = "http://localhost:8080";

export default defineConfig({
  plugins: [react()],
  build: {
    // The content security policy of internal/webui allows no data: addresses.
    assetsInlineLimit: 0,
    modulePreload: { polyfill: false },
  },
  server: { port: 5173, strictPort: true, proxy: { "/tada.v1.": api, "/auth/": api } },
  test: { environment: "jsdom" },
});
