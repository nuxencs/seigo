import type { ComponentProps } from "react";
import "./toggle.css";

type ToggleProps = Omit<ComponentProps<"input">, "type" | "children" | "size"> & { label: string; labelHidden?: boolean; busy?: boolean; size?: "regular" | "compact" };

export function Toggle({ label, labelHidden = false, busy = false, size = "regular", className = "", disabled, ...props }: ToggleProps) {
  return <label className={`toggle toggle--${size} ${labelHidden ? "toggle--label-hidden " : ""}${className}`.trim()}>
    <span className={labelHidden ? "sr-only" : "toggle__label"}>{label}</span>
    <input {...props} aria-busy={busy || undefined} disabled={disabled || busy} role="switch" type="checkbox" />
    <span aria-hidden="true" className="toggle__control" />
  </label>;
}
