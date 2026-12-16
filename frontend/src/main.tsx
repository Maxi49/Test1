import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { initTracer } from "@/lib/tracer";
import "./index.css";
import App from "./App";

initTracer();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
