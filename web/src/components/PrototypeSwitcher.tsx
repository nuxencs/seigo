import { ArrowLeft, ArrowRight } from "lucide-react";
import { useEffect } from "react";
import "./prototype-switcher.css";

type PrototypeSwitcherProps = {
  variants: readonly { key: string; name: string }[];
  current: string;
  onChange: (key: string) => void;
};

export function PrototypeSwitcher({ variants, current, onChange }: PrototypeSwitcherProps) {
  const index = variants.findIndex((variant) => variant.key === current);
  const previous = variants[(index - 1 + variants.length) % variants.length];
  const next = variants[(index + 1) % variants.length];

  useEffect(() => {
    if (!import.meta.env.DEV) return;
    function onKeyDown(event: KeyboardEvent) {
      const target = event.target;
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || target instanceof HTMLElement && target.closest("input, textarea, select, [contenteditable]")) return;
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
      event.preventDefault();
      onChange(event.key === "ArrowLeft" ? previous.key : next.key);
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [next.key, onChange, previous.key]);

  if (!import.meta.env.DEV) return null;
  return <nav aria-label="Prototype variants" className="prototype-switcher">
    <button aria-label={`Previous prototype: ${previous.name}`} onClick={() => onChange(previous.key)} title="Previous prototype (left arrow)" type="button"><ArrowLeft aria-hidden="true" /></button>
    <span aria-live="polite"><small>Prototype {index + 1} of {variants.length}</small><strong>{current}: {variants[index]?.name}</strong></span>
    <button aria-label={`Next prototype: ${next.name}`} onClick={() => onChange(next.key)} title="Next prototype (right arrow)" type="button"><ArrowRight aria-hidden="true" /></button>
  </nav>;
}
