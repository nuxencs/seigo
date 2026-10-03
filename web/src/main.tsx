import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { LazyMotion } from "motion/react";
import React from "react";
import ReactDOM from "react-dom/client";
import { router } from "./router";
import { createQueryClient } from "./lib/query-client";
import { ThemeProvider } from "./lib/theme";
import { initializeTheme } from "./lib/theme-state";
import { ToastProvider } from "./lib/toast";
import "sonner/dist/styles.css";
import "./styles/app.css";

const queryClient = createQueryClient();

const loadMotionFeatures = () => import("./lib/motion").then((module) => module.default);

initializeTheme();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <LazyMotion features={loadMotionFeatures} strict>
          <ToastProvider><RouterProvider router={router} /></ToastProvider>
        </LazyMotion>
      </ThemeProvider>
    </QueryClientProvider>
  </React.StrictMode>,
);
