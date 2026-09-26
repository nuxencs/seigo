import type { ComponentProps } from "react";

export type ButtonProps = ComponentProps<"button"> & {
  variant?: "secondary" | "primary" | "danger";
  size?: "regular" | "compact";
  wide?: boolean;
};

export function Button({ variant = "secondary", size = "regular", wide = false, className, type = "button", ...props }: ButtonProps) {
  const classes = ["button", variant !== "secondary" && `button--${variant}`, size !== "regular" && `button--${size}`, wide && "button--wide", className].filter(Boolean).join(" ");
  return <button {...props} className={classes} type={type} />;
}

export type IconButtonProps = ComponentProps<"button"> & {
  label: string;
  variant?: "secondary" | "danger";
  size?: "regular" | "compact" | "control";
};

export function IconButton({ label, variant = "secondary", size = "regular", className, title = label, "aria-label": ariaLabel = label, type = "button", ...props }: IconButtonProps) {
  const classes = ["icon-button", variant !== "secondary" && `icon-button--${variant}`, size !== "regular" && `icon-button--${size}`, className].filter(Boolean).join(" ");
  return <button {...props} aria-label={ariaLabel} className={classes} title={title} type={type} />;
}
