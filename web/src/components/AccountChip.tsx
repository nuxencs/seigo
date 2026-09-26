import { ArrowUpRight, Plus } from "lucide-react";
import type { ReactNode } from "react";
import type { RemoteAccount } from "../lib/api";

export function AccountChip({ account, children, proposed = false }: { account: RemoteAccount; children?: ReactNode; proposed?: boolean }) {
  return <span className={`people-table__account${proposed ? " people-table__account--proposed" : ""}`}>
    {children ?? <span className="people-table__account-marker"><Plus aria-hidden="true" /><span className="sr-only">Proposed link, not linked</span></span>}
    <span aria-hidden="true" className={`provider-dot provider-dot--${account.provider_kind}`} />
    <span className="people-table__label"><span>{account.connection_name}</span><span aria-hidden="true"> · </span><strong>{account.name}</strong></span>
    {account.sync_direction === "send_only" && <span className="people-table__direction" title="Send only. Supplies watch state and receives no changes."><ArrowUpRight aria-hidden="true" /><span className="sr-only">Send only</span></span>}
    {account.credential_state === "requires_pin" && <span className="people-table__pin" title="Set the account PIN in Servers before syncing.">PIN needed</span>}
  </span>;
}
