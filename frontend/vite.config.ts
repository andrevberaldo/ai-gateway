import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Em desenvolvimento, /api e /s/ vão para o gateway em localhost:8080.
// "^/s/" é regex de propósito: um prefixo "/s" pegaria também /services.
const gateway = process.env.GATEWAY_URL ?? "http://localhost:8080";
const proxy = { "/api": gateway, "^/s/": gateway };

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy,
  },
  preview: {
    port: 4173,
    proxy,
  },
});
