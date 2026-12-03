import { defineConfig } from "vite";
import { version as appVersion } from "./package.json";

export default defineConfig({
  base: "./",
  // The CAD decoder runs in a Web Worker; exclude its Node-only loader.
  define: { "process.versions.node": "undefined", "import.meta.env.VITE_NETPULSE_VERSION": JSON.stringify(appVersion) },
  worker: { rollupOptions: { external: ["module"] } },
  server: {
    fs: { allow: [".", "../LICENSE"] },
    host: "127.0.0.1",
    strictPort: true,
    port: 34115,
  },
  build: {
    target: "es2020",
    sourcemap: false,
    outDir: "dist",
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.endsWith("/LICENSE?raw")) return "license";
          if (/\/node_modules\/(react|react-dom|scheduler)\//.test(id))
            return "react";
          if (id.includes("/wailsjs/")) return "desktop-api";
        },
      },
    },
  },
});
