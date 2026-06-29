import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// During development the API + WebSocket are served by the Go binary on :8080.
// We proxy so the React dev server (on :5173) can reach them on the same origin.
const backend = process.env.OPS_BACKEND ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": { target: backend, changeOrigin: true },
      "/ws": { target: backend, ws: true, changeOrigin: true },
    },
  },
  build: {
    outDir: "dist",
  },
});
