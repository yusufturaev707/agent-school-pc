import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Dev rejimida /api so'rovlari (WebSocket ham) backend'ga yo'naltiriladi —
// shunda CORS sozlash shart emas. Production'da nginx shu ishni qiladi.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": { target: process.env.API_URL ?? "http://localhost:8000", ws: true, changeOrigin: true },
    },
  },
});
