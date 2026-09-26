import type { ComponentProps } from "react";

export function DetailButton({ emphasis = "strong", className = "", type = "button", ...props }: ComponentProps<"button"> & { emphasis?: "strong" | "heading" }) {
  return <button {...props} className={`detail-trigger detail-trigger--${emphasis} ${className}`.trim()} type={type} />;
}
