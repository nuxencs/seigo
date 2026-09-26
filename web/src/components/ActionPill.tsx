import type { ComponentProps, ReactNode } from "react";
import { Pill, type PillProps } from "./Pill";

export function ActionPill({ actions, children, className = "", size = "regular", ...props }: PillProps & { actions: ReactNode }) {
  return <Pill {...props} className={`pill--with-actions ${className}`.trim()} size={size}>
    <span className="pill__actions">{actions}</span>
    <span className="pill__content">{children}</span>
  </Pill>;
}

export function PillAction({ tone = "neutral", className = "", type = "button", ...props }: ComponentProps<"button"> & { "aria-label": string; tone?: "neutral" | "info" | "danger" }) {
  return <button {...props} className={`pill-action pill-action--${tone} ${className}`.trim()} type={type} />;
}
