import type { SyncDirection } from "../lib/api";
import { syncDirectionLabels } from "../lib/sync-direction";
import { Pill, type PillProps } from "./Pill";
import { SyncDirectionIcon } from "./SyncDirectionIcon";

export function SyncDirectionPill({ direction, ...props }: Omit<PillProps, "children" | "tone"> & { direction: SyncDirection }) {
  return <Pill {...props}><SyncDirectionIcon decorative direction={direction} />{syncDirectionLabels[direction]}</Pill>;
}
