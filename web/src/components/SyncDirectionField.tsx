import { useId, type ComponentProps } from "react";
import type { SyncDirection } from "../lib/api";
import { syncDirectionLabels } from "../lib/sync-direction";

type SyncDirectionFieldProps = Omit<ComponentProps<"select">, "children" | "value" | "onChange"> & {
  label: string;
  description?: string;
  descriptionHidden?: boolean;
  busy?: boolean;
} & ({
  allowDefault?: false;
  value: SyncDirection;
  onChange: (direction: SyncDirection) => void;
} | {
  allowDefault: true;
  value: SyncDirection | null;
  onChange: (direction: SyncDirection | null) => void;
});

export function SyncDirectionField(props: SyncDirectionFieldProps) {
  const helpID = useId();
  const { label, description, descriptionHidden = true, busy = false, className, allowDefault = false, value, onChange, disabled, "aria-describedby": describedBy, ...selectProps } = props;
  return <label className={className}>
    <span className="sr-only">{label}</span>
    <select {...selectProps} aria-busy={busy || undefined} aria-describedby={[describedBy, description ? helpID : undefined].filter(Boolean).join(" ") || undefined} disabled={disabled || busy} onChange={(event) => {
      const next = event.target.value;
      if (next === "default") {
        if (props.allowDefault) props.onChange(null);
      } else if (next === "send_only" || next === "send_receive") {
        onChange(next);
      }
    }} value={value ?? "default"}>
      {allowDefault && <option value="default">Server default</option>}
      <option value="send_receive">{syncDirectionLabels.send_receive}</option>
      <option value="send_only">{syncDirectionLabels.send_only}</option>
    </select>
    {description && <small className={descriptionHidden ? "sr-only" : undefined} id={helpID}>{description}</small>}
  </label>;
}
