import { useIsMutating, useMutation, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { api, type AccountAccessMode, type RemoteAccount } from "../lib/api";
import { useToast } from "../lib/toast-context";

export function AccountAccessSelect({ account, disabled = false }: { account: RemoteAccount; disabled?: boolean }) {
  const helpID = useId();
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const saving = useIsMutating({ mutationKey: ["account-access"] }) > 0;
  const update = useMutation({
    mutationKey: ["account-access"],
    mutationFn: (accessMode: AccountAccessMode) => api.setAccountAccess(account.id, accessMode),
    onSuccess: async (updated) => {
      pushToast(`${updated.name}: ${updated.access_mode === "read_only" ? "read only" : "read and write"}.`);
      await Promise.all(["people", "connections", "available-accounts", "account-link-suggestions", "sync", "sync-plan-mutations"].map((key) => queryClient.invalidateQueries({ queryKey: [key] })));
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const description = "Read only supplies watch state and receives no changes. Read and write supplies and receives watch state.";

  return <label className="account-access">
    <span className="sr-only">Sync access for {account.name}{account.connection_name ? ` on ${account.connection_name}` : ""}</span>
    <select aria-busy={update.isPending} aria-describedby={helpID} disabled={disabled || saving} onChange={(event) => update.mutate(event.target.value as AccountAccessMode)} title={description} value={account.access_mode ?? "read_write"}>
      <option value="read_write">Read and write</option>
      <option value="read_only">Read only</option>
    </select>
    <span className="sr-only" id={helpID}>{description}</span>
  </label>;
}
