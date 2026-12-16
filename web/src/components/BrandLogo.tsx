type BrandLogoProps = {
  className?: string;
  restClassName?: string;
};

export function BrandLogo({ className, restClassName }: BrandLogoProps) {
  return (
    <svg
      aria-hidden="true"
      className={className}
      fill="currentColor"
      focusable="false"
      viewBox="0 0 992 362"
      xmlns="http://www.w3.org/2000/svg"
    >
      <g>
        <path d="M163 55l55 39.5L163 134v-22H68c-19 0-30 11-30 28 0 11 6 20 17 27l81 51c-40-6-80-15-103-27C13 180 5 162 5 138c0-38 25-60 61-60h97z" />
        <path d="M56 306L1 266.5 56 227v22h95c19 0 30-11 30-28 0-11-6-20-17-27l-81-51c40 6 80 15 103 27 20 11 28 29 28 53 0 38-25 60-61 60H56z" />
      </g>
      <g className={restClassName}>
        <path
          d="M442 195H281c3 35 29 56 66 56 27 0 46-10 57-27l30 16c-18 29-49 44-88 44-58 0-101-43-101-103.5S288 77 345 77c57 0 97 42 97 101zm-160-29h124c-3-36-28-57-61-57-34 0-60 21-63 57z"
          fillRule="evenodd"
        />
        <circle cx="494.5" cy="24.5" r="24" />
        <rect height="197" width="35" x="477" y="82" />
        <path
          d="M718 82h34v189c0 58-41 90-101 90-44 0-74-17-89-46l27-16c12 20 34 30 62 30 41 0 67-21 67-60v-21c-16 23-41 34-72 34-58 0-99-44-99-102.5S588 77 646 77c31 0 56 12 72 35zm-68 29a67 68.5 0 1 0 0 137 67 68.5 0 1 0 0-137z"
          fillRule="evenodd"
        />
        <path
          d="M889 77a102 103.5 0 1 1 0 207 102 103.5 0 1 1 0-207zm0 35a67 68.5 0 1 0 0 137 67 68.5 0 1 0 0-137z"
          fillRule="evenodd"
        />
      </g>
    </svg>
  );
}

type BrandMarkProps = {
  className?: string;
};

export function BrandMark({ className }: BrandMarkProps) {
  return (
    <svg
      aria-hidden="true"
      className={className}
      fill="currentColor"
      focusable="false"
      viewBox="0 52 220 258"
      xmlns="http://www.w3.org/2000/svg"
    >
      <path d="M163 55l55 39.5L163 134v-22H68c-19 0-30 11-30 28 0 11 6 20 17 27l81 51c-40-6-80-15-103-27C13 180 5 162 5 138c0-38 25-60 61-60h97z" />
      <path d="M56 306L1 266.5 56 227v22h95c19 0 30-11 30-28 0-11-6-20-17-27l-81-51c40 6 80 15 103 27 20 11 28 29 28 53 0 38-25 60-61 60H56z" />
    </svg>
  );
}
