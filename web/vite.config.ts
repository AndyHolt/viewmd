import { createHash } from "node:crypto"
import { readFileSync } from "node:fs"
import { createRequire } from "node:module"
import { dirname, join } from "node:path"
import tailwindcss from "@tailwindcss/vite"
import { defineConfig, type Plugin } from "vite"

function bundleMermaid(): Plugin {
  // Subresource requests from the opaque sandbox are cross-origin. Put the
  // trusted classic script in the frame response with a CSP hash, so loading
  // it doesn't require exceptions to the server's same-origin boundary.
  const bundle = createRequire(import.meta.url).resolve("@mermaid-js/tiny")
  const packageDir = dirname(dirname(bundle))
  return {
    name: "bundle-mermaid",
    apply: "build",
    generateBundle() {
      const script = [readFileSync(bundle, "utf8"), readFileSync(new URL("./diagram/runner.js", import.meta.url), "utf8")]
        .join("\n").replace(/\r\n?/g, "\n")
      // Refuse an upstream bundle that could change the HTML parser's script
      // state. Revisit the embedding strategy if the upstream format changes.
      if (/<\/?script\b/i.test(script)) throw new Error("Mermaid bundle contains an HTML script tag")
      const shell = readFileSync(new URL("./diagram/index.html", import.meta.url), "utf8")
      this.emitFile({
        type: "asset", fileName: "diagram.html",
        source: shell.replace("<!-- diagram script -->", () => `<script>${script}</script>`),
      })
      this.emitFile({
        type: "asset", fileName: "diagram-script.sha256",
        source: createHash("sha256").update(script).digest("base64"),
      })
      this.emitFile({
        type: "asset", fileName: ".vite/mermaid-license.md",
        source: ["LICENSE", "THIRD_PARTY_NOTICES"].map((name) => readFileSync(join(packageDir, name), "utf8")).join("\n\n"),
      })
    },
  }
}

export default defineConfig({
  plugins: [tailwindcss(), bundleMermaid()],
  build: {
    outDir: "../internal/preview/webdist",
    emptyOutDir: true,
    license: true,
    rolldownOptions: {
      // This is a browser-only bundle, so Radix's "use client" directives
      // have no server component boundary to preserve.
      checks: { moduleLevelDirective: false },
      output: { comments: { legal: true } },
    },
  },
})
