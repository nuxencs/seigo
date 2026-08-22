import type { QueryClient } from "@tanstack/react-query";
import type { InventoryScanStatus, InventoryView } from "./api";

export function refreshAfterMatchConfigurationChange(queryClient: QueryClient) {
  queryClient.removeQueries({ queryKey: ["inventory"] });
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: ["inventory-summary"] }),
    queryClient.invalidateQueries({ queryKey: ["overview"] }),
  ]);
}

export async function refreshAfterInventoryScan(queryClient: QueryClient) {
  queryClient.removeQueries({ queryKey: ["inventory"], type: "inactive" });
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ["inventory"], refetchType: "active" }),
    queryClient.invalidateQueries({ queryKey: ["inventory-summary"] }),
    queryClient.invalidateQueries({ queryKey: ["overview"] }),
  ]);
}

export function withInventoryScanStatus(current: InventoryView | undefined, status: InventoryScanStatus) {
  if (!current) return current;
  if (sameScanStatus(current.scan, status)) return current;
  return { ...current, scan: status };
}

function sameScanStatus(left: InventoryScanStatus, right: InventoryScanStatus) {
  return left.state === right.state
    && left.started_at === right.started_at
    && left.completed_at === right.completed_at
    && left.error === right.error;
}
