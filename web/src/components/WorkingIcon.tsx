import { RefreshCw } from "lucide-react";

export function WorkingIcon({ active }: { active: boolean }) {
  return (
    <span className={`working-icon${active ? " working-icon--active" : ""}`}>
      <RefreshCw aria-hidden="true" />
    </span>
  );
}
