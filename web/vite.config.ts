import tailwindcss from "@tailwindcss/vite"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [tailwindcss()],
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
