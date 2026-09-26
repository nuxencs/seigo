import type { ReactNode } from "react";

type PanelHeaderProps = { id?: string; title: ReactNode; description?: ReactNode; actions?: ReactNode; className?: string };

export function PanelHeader({ id, title, description, actions, className = "" }: PanelHeaderProps) {
  const heading = <h2 id={id}>{title}</h2>;
  return <div className={`panel-heading ${className}`.trim()}>
    {description ? <div>{heading}<p className="panel-heading__description">{description}</p></div> : heading}
    {actions}
  </div>;
}
