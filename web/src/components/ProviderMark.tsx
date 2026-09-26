import type { ProviderKind } from "../lib/api";
import "./provider-mark.css";

export function ProviderMark({ kind, variant = "dot", className = "", label }: { kind?: ProviderKind; variant?: "dot" | "tile"; className?: string; label?: string }) {
  return <span aria-hidden={label ? undefined : true} aria-label={label} className={`provider-mark provider-mark--${variant} provider-mark--${kind ?? "unknown"} ${className}`.trim()} role={label ? "img" : undefined}>
    {variant === "tile" && (kind?.slice(0, 1).toUpperCase() ?? "?")}
  </span>;
}
