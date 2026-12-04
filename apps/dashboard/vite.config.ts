import path from "node:path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

const backend = process.env.BACKEND_URL ?? "http://localhost:8080"

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": path.resolve(import.meta.dirname, "src") } },
  server: {
    proxy: { "/api": backend, "/auth": backend, "/mock": backend, "/healthz": backend },
  },
  // The Go server embeds this folder (internal/web/dist).
  build: { outDir: "../server/internal/web/dist", emptyOutDir: true },
})
