import { createContext, useContext } from "react";

export type ToastTone = "success" | "error" | "info" | "warning";
export type ToastOptions = { duration?: number; tone?: ToastTone };
export type ToastContextValue = { pushToast: (message: string, options?: ToastOptions) => void };

export const ToastContext = createContext<ToastContextValue | null>(null);

export function useToast() {
  const value = useContext(ToastContext);
  if (!value) throw new Error("useToast must be used within ToastProvider");
  return value;
}
