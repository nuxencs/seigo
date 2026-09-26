import type { SyncDirection } from "./api";

export const syncDirectionLabels: Record<SyncDirection, string> = {
  send_only: "Send only",
  send_receive: "Send and receive",
};

export const syncDirectionDescriptions: Record<SyncDirection, string> = {
  send_only: "Send only. Supplies watch state and receives no changes.",
  send_receive: "Send and receive. Supplies and receives watch state.",
};

export const syncDirectionHelp = "Send only supplies watch state and receives no changes. Send and receive supplies and receives watch state.";
