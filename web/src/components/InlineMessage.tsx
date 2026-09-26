import type { ComponentProps, ReactNode } from "react";

type InlineMessageProps = ComponentProps<"div"> & { tone?: "error" | "warning" | "success" | "info"; compact?: boolean; actions?: ReactNode };

export function InlineMessage({ tone = "error", compact = false, actions, children, className = "", role, ...props }: InlineMessageProps) {
  return <div {...props} className={`message message--${tone}${compact ? " message--compact" : ""}${actions ? " message--with-actions" : ""} ${className}`.trim()} role={role ?? (tone === "error" ? "alert" : "status")}>
    {actions ? <><span>{children}</span>{actions}</> : children}
  </div>;
}
