import { defineConfig } from "vite";
import { version as appVersion } from "./package.json";
import { build as bundleScript } from "esbuild";
import { transformAsync } from "@babel/core";
import { legacyTheme } from "./build-support/legacy-theme";
import textOnlyReactDOM from "./build-support/react-text-dom";

async function classicES5(code: string, preserveNativeTypeof = false) {
  const result = await transformAsync(code, {
    babelrc: false,
    configFile: false,
    comments: false,
    compact: true,
    minified: true,
    presets: [["@babel/preset-env", {
      targets: { ie: "11" },
      modules: false,
      // Polyfills must be able to distinguish native symbols from their object fallback.
      exclude: preserveNativeTypeof ? ["@babel/plugin-transform-typeof-symbol"] : [],
    }]],
  });
  if (!result?.code) throw Error("ES5 WebView bundle was not generated");
  return "(function(){" + result.code + "})();";
}

export default defineConfig({
  base: "./",
  define: { "import.meta.env.VITE_NETPULSE_VERSION": JSON.stringify(appVersion) },
  build: {
    target: "es2019",
    cssTarget: "chrome44",
    cssCodeSplit: false,
    modulePreload: false,
    rollupOptions: { output: { format: "iife", inlineDynamicImports: true } },
  },
  plugins: [
    textOnlyReactDOM(),
    {
      name: "classic-webview",
      enforce: "post",
      async generateBundle(_, bundle) {
        const boot = await bundleScript({
          entryPoints: ["build-support/webview-polyfills.js"],
          bundle: true,
          format: "iife",
          minify: true,
          write: false,
        });
        this.emitFile({
          type: "asset",
          fileName: "webview-compat.js",
          source: await classicES5(boot.outputFiles[0].text, true),
        });

        for (const file of Object.values(bundle)) {
          if (file.type === "chunk") {
            file.code = await classicES5(file.code);
          } else if (file.fileName.endsWith(".css")) {
            const theme = legacyTheme(String(file.source));
            file.source = theme.normal;
            this.emitFile({
              type: "asset",
              fileName: "assets/legacy-light.css",
              source: theme.light,
            });
          } else if (file.fileName === "index.html") {
            file.source = String(file.source)
              .replace(/<script type="module"[^>]*src="([^"]+)"[^>]*>/g,
                '<script src="./webview-compat.js"></script>\n  <script defer src="$1">')
              .replace("</head>", '  <link rel="stylesheet" id="legacy-light-theme" href="./assets/legacy-light.css" media="not all">\n</head>');
          }
        }
      },
    },
  ],
});
