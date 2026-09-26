import type { ReactNode } from "react";

type EmptyStateProps = { title?: ReactNode; description: ReactNode; icon?: ReactNode; action?: ReactNode; className?: string };

export function EmptyState({ title, description, icon, action, className = "" }: EmptyStateProps) {
  return title ? <div className={`empty-panel ${className}`.trim()}>{icon}<div><h2>{title}</h2><p>{description}</p>{action}</div></div>
    : <div className={`empty-row${action ? " empty-row--action" : ""} ${className}`.trim()}>{icon}<span>{description}</span>{action}</div>;
}
