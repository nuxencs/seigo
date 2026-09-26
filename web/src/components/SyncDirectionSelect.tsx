import { useIsMutating, useMutation, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { api, type SyncDirection, type RemoteAccount } from "../lib/api";
import { useToast } from "../lib/toast-context";

export function SyncDirectionSelect({ account, disabled = false }: { account: RemoteAccount; disabled?: boolean }) {
  const helpID = useId();
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const saving = useIsMutating({ mutationKey: ["account-sync-direction"] }) > 0;
  const update = useMutation({
    mutationKey: ["account-sync-direction"],
    mutationFn: (direction: SyncDirection) => api.setAccountSyncDirection(account.id, direction),
    onSuccess: async (updated) => {
      pushToast(`${updated.name}: ${updated.sync_direction === "send_only" ? "send only" : "send and receive"}.`);
      await Promise.all(["people", "connections", "available-accounts", "account-link-suggestions", "sync", "sync-plan-mutations"].map((key) => queryClient.invalidateQueries({ queryKey: [key] })));
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const description = "Send only supplies watch state and receives no changes. Send and receive supplies and receives watch state.";

  return <label className="account-sync-direction">
    <span className="sr-only">Sync direction for {account.name}{account.connection_name ? ` on ${account.connection_name}` : ""}</span>
    <select aria-busy={update.isPending} aria-describedby={helpID} disabled={disabled || saving} onChange={(event) => update.mutate(event.target.value as SyncDirection)} title={description} value={account.sync_direction ?? "send_receive"}>
      <option value="send_receive">Send and receive</option>
      <option value="send_only">Send only</option>
    </select>
    <span className="sr-only" id={helpID}>{description}</span>
  </label>;
}
