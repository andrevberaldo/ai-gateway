import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Em desenvolvimento, /api e /s vão para o gateway em localhost:8080.
const gateway = process.env.GATEWAY_URL ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: { "/api": gateway, "/s": gateway },
  },
  preview: {
    port: 4173,
    proxy: { "/api": gateway, "/s": gateway },
  },
});
