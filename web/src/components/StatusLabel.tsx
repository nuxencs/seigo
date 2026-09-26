import { Pill, type PillProps, type PillTone } from "./Pill";

const statusTones: Record<string, PillTone> = {
  warning: "warning", suggested: "warning", attention: "warning",
  danger: "danger", conflict: "danger", blocked: "danger", failed: "danger", degraded: "danger",
  running: "info", applying: "info",
};

export function StatusLabel({ state, children, className = "", ...props }: Omit<PillProps, "tone"> & { state: string }) {
  const label = state.replaceAll("_", " ");
  return <Pill {...props} className={`status-label ${className}`.trim()} tone={statusTones[state] ?? "neutral"}>{children ?? label.charAt(0).toUpperCase() + label.slice(1)}</Pill>;
}
