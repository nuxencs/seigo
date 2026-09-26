import { useIsMutating, useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type Connection, type SyncDirection, type RemoteAccount } from "../lib/api";
import { syncDirectionHelp, syncDirectionLabels } from "../lib/sync-direction";
import { useToast } from "../lib/toast-context";
import { SyncDirectionField } from "./SyncDirectionField";

type DirectionChange = { accountID: string; direction: SyncDirection | null } | { connectionID: string; direction: SyncDirection };

function useDirectionChange() {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const saving = useIsMutating({ mutationKey: ["sync-direction"] }) > 0;
  const update = useMutation({
    mutationKey: ["sync-direction"],
    mutationFn: (change: DirectionChange): Promise<Connection | RemoteAccount> => "accountID" in change ? api.setAccountSyncDirection(change.accountID, change.direction) : api.setServerSyncDirection(change.connectionID, change.direction),
    onSuccess: async (updated, change) => {
      const direction = syncDirectionLabels[updated.sync_direction].toLowerCase();
      pushToast(`${updated.name}${"connectionID" in change ? " default" : ""}: ${change.direction === null ? `server default (${direction})` : direction}.`);
      await Promise.all(["people", "connections", "available-accounts", "account-link-suggestions", "overview", "sync", "sync-plan-mutations"].map((key) => queryClient.invalidateQueries({ queryKey: [key] })));
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  return { update, saving };
}

export function ServerSyncDirectionSelect({ connection, disabled = false }: { connection: Connection; disabled?: boolean }) {
  const { update, saving } = useDirectionChange();
  return <SyncDirectionField busy={update.isPending} className="server-sync-direction" description={`${syncDirectionHelp} Applies to all accounts without an override, including new accounts.`} disabled={disabled || saving} label={`Sync direction for ${connection.name}`} onChange={(direction) => update.mutate({ connectionID: connection.id, direction })} value={connection.sync_direction} />;
}

export function SyncDirectionSelect({ account, serverDirection, disabled = false }: { account: RemoteAccount; serverDirection: SyncDirection; disabled?: boolean }) {
  const { update, saving } = useDirectionChange();
  const inherited = account.sync_direction_override == null;
  const description = `${syncDirectionHelp} Server default: ${syncDirectionLabels[serverDirection]}.`;
  return <SyncDirectionField allowDefault busy={update.isPending} className={`account-sync-direction${inherited ? "" : " account-sync-direction--override"}`} description={`${description}${!inherited ? " This account overrides the server default." : ""}`} disabled={disabled || saving} label={`Sync direction for ${account.name}${account.connection_name ? ` on ${account.connection_name}` : ""}`} onChange={(direction) => update.mutate({ accountID: account.id, direction })} title={description} value={account.sync_direction_override} />;
}
