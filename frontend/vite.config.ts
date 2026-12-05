import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In development, /api and /s/ go to the gateway at localhost:8080.
// "^/s/" is a regex on purpose: a plain "/s" prefix would also match /services.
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
