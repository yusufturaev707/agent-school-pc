import { createLogger, defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Dev rejimida /api va /ws so'rovlari Go serverga yo'naltiriladi — CORS sozlash shart emas.
// Production'da nginx shu ishni qiladi (bitta domen).
const target = process.env.API_URL ?? "http://localhost:8080";

// Brauzer sahifani yangilaganda yoki Go server qayta ishga tushganda WebSocket proksi
// "ECONNRESET / ECONNABORTED / EPIPE" deb yozadi — bu xato emas (ulanish shunchaki yopildi,
// sahifa o'zi qayta ulanadi). Shu shovqinni yashiramiz, qolgan xatolar odatdagidek chiqadi.
const QUIET = new Set(["ECONNRESET", "ECONNABORTED", "EPIPE"]);
const logger = createLogger();
const logError = logger.error.bind(logger);
logger.error = (msg, opts) => {
  const code = (opts?.error as { code?: string } | undefined)?.code;
  if (msg.includes("ws proxy") && code && QUIET.has(code)) return;
  logError(msg, opts);
};

export default defineConfig({
  customLogger: logger,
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
