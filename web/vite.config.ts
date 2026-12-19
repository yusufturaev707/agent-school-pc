import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Dev rejimida /api va /ws so'rovlari Go serverga yo'naltiriladi — CORS sozlash shart emas.
// Production'da nginx shu ishni qiladi (bitta domen).
const target = process.env.API_URL ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react()],
  // Xarita bo'lagi (MapLibre, ~1 MB, gzip ~270 KB) faqat xarita ochilganda yuklanadi — ogohlantirish shart emas
  build: { chunkSizeWarningLimit: 1100 },
  server: {
    port: 5173,
    proxy: {
      "/api": { target, changeOrigin: true },
      // changeOrigin: false — server WebSocket'da Origin va Host bir xilligini tekshiradi
      "/ws": { target, ws: true, changeOrigin: false },
    },
  },
});
