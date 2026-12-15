import tailwindcss from "@tailwindcss/vite"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [tailwindcss()],
  build: {
    outDir: "../internal/preview/webdist",
    emptyOutDir: true,
    rolldownOptions: { output: { comments: { legal: true } } },
  },
})
