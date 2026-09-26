import type { ComponentProps } from "react";
import "./pill.css";

export type PillTone = "neutral" | "success" | "warning" | "danger" | "info";
type PillStyle = { tone?: PillTone; size?: "compact" | "regular"; variant?: "soft" | "outline" | "suggested" };
export type PillProps = ComponentProps<"span"> & PillStyle;

function pillClasses({ tone = "neutral", size = "compact", variant = "soft" }: PillStyle, className = "") {
  return `pill pill--${tone} pill--${size} pill--${variant} ${className}`.trim();
}

export function Pill({ tone, size, variant, className, ...props }: PillProps) {
  return <span {...props} className={pillClasses({ tone, size, variant }, className)} />;
}

export function PillButton({ tone = "neutral", size = "regular", variant = "suggested", className, children, type = "button", ...props }: ComponentProps<"button"> & PillStyle) {
  return <button {...props} className={pillClasses({ tone, size, variant }, `pill-button ${className ?? ""}`)} type={type}>{children}</button>;
}
