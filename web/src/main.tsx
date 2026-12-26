import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { App } from "./App";
import { AuthProvider } from "./auth/AuthContext";
import { applyInitialTheme } from "./lib/theme";
// MD3 shrifti — Roboto (o'zgaruvchan og'irlik 100–900). Brauzer faqat kerakli harf to'plamini yuklaydi.
import "@fontsource-variable/roboto/wght.css";
import "./styles.css";

applyInitialTheme(); // React'dan oldin — sahifa "yorug' miltillamasin"

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <BrowserRouter>
      <AuthProvider>
        <App />
      </AuthProvider>
    </BrowserRouter>
  </StrictMode>,
);
