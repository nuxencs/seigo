import { useIsMutating, useMutation, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { api, type Connection, type SyncDirection, type RemoteAccount } from "../lib/api";
import { useToast } from "../lib/toast-context";

type DirectionChange = { accountID: string; direction: SyncDirection | null } | { connectionID: string; direction: SyncDirection };
const directionDescription = "Send only supplies watch state and receives no changes. Send and receive supplies and receives watch state.";

function useDirectionChange() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const saving = useIsMutating({ mutationKey: ["sync-direction"] }) > 0;
  const update = useMutation({
    mutationKey: ["sync-direction"],
    mutationFn: (change: DirectionChange): Promise<Connection | RemoteAccount> => "accountID" in change ? api.setAccountSyncDirection(change.accountID, change.direction) : api.setServerSyncDirection(change.connectionID, change.direction),
    onSuccess: async (updated, change) => {
      const direction = updated.sync_direction === "send_only" ? "send only" : "send and receive";
      pushToast(`${updated.name}${"connectionID" in change ? " default" : ""}: ${change.direction === null ? `server default (${direction})` : direction}.`);
      await Promise.all(["people", "connections", "available-accounts", "account-link-suggestions", "overview", "sync", "sync-plan-mutations"].map((key) => queryClient.invalidateQueries({ queryKey: [key] })));
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  return { update, saving };
}

export function ServerSyncDirectionSelect({ connection, disabled = false }: { connection: Connection; disabled?: boolean }) {
  const { update, saving } = useDirectionChange();
  const helpID = useId();
  return <label className="server-sync-direction">
    <span className="sr-only">Sync direction for {connection.name}</span>
    <select aria-busy={update.isPending} aria-describedby={helpID} disabled={disabled || saving} onChange={(event) => update.mutate({ connectionID: connection.id, direction: event.target.value as SyncDirection })} value={connection.sync_direction}>
      <option value="send_receive">Send and receive</option>
      <option value="send_only">Send only</option>
    </select>
    <span className="sr-only" id={helpID}>{directionDescription} Applies to all accounts without an override, including new accounts.</span>
  </label>;
}

export function SyncDirectionSelect({ account, serverDirection, disabled = false }: { account: RemoteAccount; serverDirection: SyncDirection; disabled?: boolean }) {
  const helpID = useId();
  const { update, saving } = useDirectionChange();
  const inherited = account.sync_direction_override == null;
  const description = `${directionDescription} Server default: ${serverDirection === "send_only" ? "Send only" : "Send and receive"}.`;
  return <label className={`account-sync-direction${inherited ? "" : " account-sync-direction--override"}`}>
    <span className="sr-only">Sync direction for {account.name}{account.connection_name ? ` on ${account.connection_name}` : ""}</span>
    <select aria-busy={update.isPending} aria-describedby={helpID} disabled={disabled || saving} onChange={(event) => update.mutate({ accountID: account.id, direction: event.target.value === "default" ? null : event.target.value as SyncDirection })} title={description} value={account.sync_direction_override ?? "default"}>
      <option value="default">Server default</option>
      <option value="send_only">Send only</option>
      <option value="send_receive">Send and receive</option>
    </select>
    <span className="sr-only" id={helpID}>{description}{!inherited && " This account overrides the server default."}</span>
  </label>;
}
