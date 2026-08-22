import { m, useReducedMotion } from "motion/react";
import { useEffect, useState, type ReactNode } from "react";

type MotionPageProps = {
  children: ReactNode;
  className?: string;
};

let hasMountedPage = false;

export function MotionPage({ children, className = "page" }: MotionPageProps) {
  const reduceMotion = useReducedMotion();
  const [animateEntry] = useState(() => hasMountedPage);

  useEffect(() => {
    hasMountedPage = true;
  }, []);

  return (
    <m.main
      animate={{ opacity: 1, y: 0 }}
      className={className}
      initial={!animateEntry || reduceMotion ? false : { opacity: 0, y: 8 }}
      transition={{ duration: 0.2, ease: [0.16, 1, 0.3, 1] }}
    >
      {children}
    </m.main>
  );
}
