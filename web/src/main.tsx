import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { LazyMotion } from "motion/react";
import React from "react";
import ReactDOM from "react-dom/client";
import { router } from "./router";
import { ThemeProvider } from "./lib/theme";
import { initializeTheme } from "./lib/theme-state";
import { ToastProvider } from "./lib/toast";
import "sonner/dist/styles.css";
import "./styles/app.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: true,
      retry: 1,
      staleTime: 15_000,
    },
  },
});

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
