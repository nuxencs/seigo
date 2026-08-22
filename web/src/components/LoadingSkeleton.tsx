type LoadingSkeletonProps = {
  count?: number;
  label: string;
  variant?: "list" | "review" | "table";
};

export function LoadingSkeleton({ count = 4, label, variant = "list" }: LoadingSkeletonProps) {
  return (
    <div aria-label={label} className={`skeleton-list skeleton-list--${variant}`} role="status">
      {Array.from({ length: count }, (_, index) => (
        <div className="skeleton-row" key={index}>
          <>
            <span className="skeleton-block skeleton-block--short" />
            <span className="skeleton-block" />
            {variant !== "list" && <span className="skeleton-block" />}
            {variant !== "list" && <span className="skeleton-block skeleton-block--short" />}
            {variant === "review" && <span className="skeleton-block skeleton-block--action" />}
          </>
        </div>
      ))}
      <span className="sr-only">{label}</span>
    </div>
  );
}

export function MatchTableSkeletonRows({ count = 8, grouped }: { count?: number; grouped: boolean }) {
  return Array.from({ length: count }, (_, index) => <tr aria-hidden="true" className="skeleton-table-row" key={index}>
    <td><span className="skeleton-cell"><span className="skeleton-block skeleton-block--title" />{!grouped && <span className="skeleton-block skeleton-block--metadata" />}</span></td>
    <td><span className="skeleton-cell"><span className={`skeleton-block ${grouped ? "skeleton-block--count" : "skeleton-block--server"}`} /><span className="skeleton-block skeleton-block--metadata" /></span></td>
    <td><span className="skeleton-cell"><span className={`skeleton-block ${grouped ? "skeleton-block--person" : "skeleton-block--identity"}`} />{!grouped && <span className="skeleton-block skeleton-block--metadata" />}</span></td>
    <td><span className="skeleton-cell"><span className="skeleton-block skeleton-block--status" />{!grouped && <span className="skeleton-block skeleton-block--reason" />}</span></td>
  </tr>);
}

export function ActivityTableSkeletonRows({ count = 8 }: { count?: number }) {
  return Array.from({ length: count }, (_, index) => <tr aria-hidden="true" className="skeleton-table-row" key={index}>
    <td><span className="skeleton-cell"><span className="skeleton-block skeleton-block--title" /><span className="skeleton-block skeleton-block--metadata" /></span></td>
    <td><span className="skeleton-block skeleton-block--short" /></td>
    <td><span className="skeleton-block skeleton-block--status" /></td>
    <td><span className="skeleton-block skeleton-block--identity" /></td>
  </tr>);
}
