import { m, useReducedMotion } from "motion/react";
import { useLayoutEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from "react";

type StatefulButtonProps = Omit<ButtonHTMLAttributes<HTMLButtonElement>, "children"> & {
  active: boolean;
  activeContent: ReactNode;
  idleContent: ReactNode;
};

export function StatefulButton({ active, activeContent, idleContent, ...props }: StatefulButtonProps) {
  const reduceMotion = useReducedMotion();
  const idleState = useRef<HTMLSpanElement>(null);
  const activeState = useRef<HTMLSpanElement>(null);
  const [widths, setWidths] = useState<{ active?: number; idle?: number }>({});
  const visible = { filter: "blur(0px)", opacity: 1, y: 0 };
  const hidden = { filter: reduceMotion ? "blur(0px)" : "blur(2px)", opacity: 0, y: reduceMotion ? 0 : -3 };
  const transition = { duration: reduceMotion ? 0.08 : 0.16, ease: [0.16, 1, 0.3, 1] as const };
  const targetWidth = active ? widths.active : widths.idle;

  useLayoutEffect(() => {
    const measure = () => {
      const idle = idleState.current?.getBoundingClientRect().width;
      const active = activeState.current?.getBoundingClientRect().width;
      if (idle === undefined || active === undefined) return;
      setWidths((current) => current.idle === idle && current.active === active ? current : { active, idle });
    };
    measure();
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    if (idleState.current) observer?.observe(idleState.current);
    if (activeState.current) observer?.observe(activeState.current);
    return () => {
      observer?.disconnect();
    };
  }, []);

  return (
    <button {...props}>
      <span
        className="button-state-frame"
        style={targetWidth !== undefined ? { width: targetWidth } : undefined}
      >
        <m.span
          animate={active ? hidden : visible}
          aria-hidden={active}
          className="button-state"
          initial={false}
          ref={idleState}
          transition={transition}
        >
          {idleContent}
        </m.span>
        <m.span
          animate={active ? visible : { ...hidden, y: reduceMotion ? 0 : 3 }}
          aria-hidden={!active}
          className="button-state"
          initial={false}
          ref={activeState}
          transition={transition}
        >
          {activeContent}
        </m.span>
      </span>
    </button>
  );
}
