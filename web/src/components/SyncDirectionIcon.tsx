import { ArrowDownUp, ArrowUpRight } from "lucide-react";
import type { SyncDirection } from "../lib/api";
import { syncDirectionDescriptions, syncDirectionLabels } from "../lib/sync-direction";
import "./sync-direction-icon.css";

export function SyncDirectionIcon({ direction, decorative = false, className = "" }: { direction: SyncDirection; decorative?: boolean; className?: string }) {
  return <span aria-hidden={decorative || undefined} className={`sync-direction-icon ${className}`.trim()} title={syncDirectionDescriptions[direction]}>
    {direction === "send_only" ? <ArrowUpRight aria-hidden="true" /> : <ArrowDownUp aria-hidden="true" className="sync-direction-icon__both" />}
    {!decorative && <span className="sr-only">{syncDirectionLabels[direction]}</span>}
  </span>;
}
