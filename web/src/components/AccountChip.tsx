import { ArrowUpRight } from "lucide-react";
import type { ReactNode } from "react";
import "./account-chip.css";
import { ActionPill } from "./ActionPill";
import type { RemoteAccount } from "../lib/api";

export function AccountChip({ account, children }: { account: RemoteAccount; children: ReactNode }) {
  return <ActionPill actions={children} className="account-chip">
    <AccountChipContent account={account} />
  </ActionPill>;
}

export function AccountChipContent({ account }: { account: RemoteAccount }) {
  return <>
    <span aria-hidden="true" className={`provider-dot provider-dot--${account.provider_kind}`} />
    <span className="account-chip__label"><span>{account.connection_name}</span><span aria-hidden="true"> · </span><strong>{account.name}</strong></span>
    {account.sync_direction === "send_only" && <span className="account-chip__direction" title="Send only. Supplies watch state and receives no changes."><ArrowUpRight aria-hidden="true" /><span className="sr-only">Send only</span></span>}
    {account.credential_state === "requires_pin" && <span className="account-chip__pin" title="Set the account PIN in Servers before syncing.">PIN needed</span>}
  </>;
}
