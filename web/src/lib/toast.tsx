import { AlertTriangle, CheckCircle2, Info, X, XCircle } from "lucide-react";
import { useCallback, useMemo, useRef, type CSSProperties, type ReactNode } from "react";
import { Toaster, toast as sonnerToast, type ExternalToast, type ToastClassnames, type ToasterProps } from "sonner";
import { useTheme } from "./theme-state";
import { ToastContext, type ToastOptions } from "./toast-context";

const icons = {
  success: <CheckCircle2 aria-hidden="true" />,
  error: <XCircle aria-hidden="true" />,
  info: <Info aria-hidden="true" />,
  warning: <AlertTriangle aria-hidden="true" />,
  close: <X aria-hidden="true" />,
} satisfies NonNullable<ToasterProps["icons"]>;

const classNames = {
  toast: "seigo-toast",
  content: "seigo-toast__content",
  title: "seigo-toast__title",
  icon: "seigo-toast__icon",
  closeButton: "seigo-toast__close",
  success: "seigo-toast--success",
  error: "seigo-toast--error",
  info: "seigo-toast--info",
  warning: "seigo-toast--warning",
} satisfies ToastClassnames;

function showToast(message: string, options: ToastOptions) {
  const tone = options.tone ?? "success";
  const sonnerOptions: ExternalToast = {
    duration: options.duration ?? (tone === "error" ? 8_000 : 5_000),
  };
  switch (tone) {
    case "error": sonnerToast.error(message, sonnerOptions); break;
    case "info": sonnerToast.info(message, sonnerOptions); break;
    case "warning": sonnerToast.warning(message, sonnerOptions); break;
    default: sonnerToast.success(message, sonnerOptions);
  }
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const { resolved } = useTheme();
  const layerRef = useRef<HTMLDivElement>(null);
  const pushToast = useCallback((message: string, options: ToastOptions = {}) => {
    const layer = layerRef.current;
    if (layer && "showPopover" in layer) {
      if (layer.matches(":popover-open")) layer.hidePopover();
      layer.showPopover();
    }
    showToast(message, options);
  }, []);
  const value = useMemo(() => ({ pushToast }), [pushToast]);
  return <ToastContext.Provider value={value}>{children}<div className="seigo-toast-layer" popover="manual" ref={layerRef}><Toaster
      className="seigo-toaster"
      closeButton
      customAriaLabel="Notifications"
      duration={5_000}
      gap={8}
      icons={icons}
      mobileOffset={16}
      offset={20}
      position="bottom-right"
      style={{ "--width": "380px" } as CSSProperties}
      swipeDirections={["right"]}
      theme={resolved}
      toastOptions={{ classNames, closeButtonAriaLabel: "Dismiss notification", unstyled: true }}
      visibleToasts={3}
    /></div></ToastContext.Provider>;
}
