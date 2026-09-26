import type { ReactNode } from "react";
import "./account-chip.css";
import { ActionPill } from "./ActionPill";
import type { RemoteAccount } from "../lib/api";
import { ProviderMark } from "./ProviderMark";
import { SyncDirectionIcon } from "./SyncDirectionIcon";

export function AccountChip({ account, children }: { account: RemoteAccount; children: ReactNode }) {
  return <ActionPill actions={children} className="account-chip">
    <AccountChipContent account={account} />
  </ActionPill>;
}

export function AccountChipContent({ account }: { account: RemoteAccount }) {
  return <>
    <ProviderMark kind={account.provider_kind} />
    <span className="account-chip__label"><span>{account.connection_name}</span><span aria-hidden="true"> · </span><strong>{account.name}</strong></span>
    <SyncDirectionIcon direction={account.sync_direction} />
    {account.credential_state === "requires_pin" && <span className="account-chip__pin" title="Set the account PIN in Servers before syncing.">PIN needed</span>}
  </>;
}
