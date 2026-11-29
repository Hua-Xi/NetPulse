import type React from "react";
export function Icon({ name, size = 20 }: { name: string; size?: number }) {
  const paths: Record<string, React.ReactNode> = {
    printer: <><path d="M6 8V3h12v5M6 17H3V9h18v8h-3"/><path d="M6 14h12v7H6zM16 11h2"/></>,
    home: <path d="M3 10l9-7 9 7v10H4V10m5 10v-7h6v7" />,
    spark: (
      <path d="M12 2l2.4 7.6L22 12l-7.6 2.4L12 22l-2.4-7.6L2 12l7.6-2.4Z" />
    ),
    scan: <path d="M3 8V3h5m8 0h5v5m0 8v5h-5M8 21H3v-5m1-4h16" />,
    tools: <path d="M4 7h16v13H4z M9 7V4h6v3 M4 12h16m-10 0v2h4v-2" />,
    monitor: <path d="M3 4h18v13H3z M8 21h8m-4-4v4" />,
    bars: <path d="M4 20V12h3v8zm7 0V4h3v16zm7 0V8h3v12z" />,
    grid: <path d="M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z" />,
    radar: <path d="M12 12l7-8m-2 3a7 7 0 1 0 2 4m-7-2a3 3 0 1 0 3 3" />,
    swap: <path d="M3 7h16l-4-4m6 14H5l4 4" />,
    sun: (
      <path d="M12 1v3m0 16v3M1 12h3m16 0h3M4 4l2 2m12 12 2 2M4 20l2-2M18 6l2-2 M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0" />
    ),
    moon: <path d="M20 15A9 9 0 0 1 9 4a8 8 0 1 0 11 11" />,
    search: <path d="M15 15l6 6m-4-11a7 7 0 1 1-14 0 7 7 0 1 1 14 0" />,
    camera: <path d="M3 9h12v10H3z M15 12l6-3v10l-6-3" />,
    wifi: (
      <path d="M2 8a16 16 0 0 1 20 0M5 12a11 11 0 0 1 14 0m-11 4a6 6 0 0 1 8 0m-5 4h2" />
    ),

    pulse: (
      <>
        <path d="M2 12h4l3-8 5 16 3-8h5" />
      </>
    ),
    route: (
      <>
        <circle cx="5" cy="5" r="2" />
        <circle cx="19" cy="19" r="2" />
        <path d="M7 5h8a4 4 0 0 1 0 8H9a4 4 0 0 0 0 8h8" />
      </>
    ),
    check: (
      <>
        <path d="m5 12 4 4L19 6" />
      </>
    ),
    shield: (
      <>
        <path d="M12 3 4 6v6c0 5 8 9 8 9s8-4 8-9V6l-8-3Z" />
        <path d="m8 12 3 3 5-6" />
      </>
    ),
    history: (
      <>
        <path d="M3 11a9 9 0 1 1 3 8M3 4v7h7" />
        <path d="M12 7v5l3 2" />
      </>
    ),
    play: <path d="m8 5 11 7-11 7Z" />,
    stop: <rect x="6" y="6" width="12" height="12" rx="2" />,
    arrow: (
      <>
        <path d="M12 3v12m-4-4 4 4 4-4M5 16v5h14v-5" />
      </>
    ),
    chevron: <path d="m8 10 4 4 4-4" />,
    refresh: (
      <>
        <path d="M20 7v5h-5M4 17v-5h5" />
        <path d="M6 6a8 8 0 0 1 14 6M4 12a8 8 0 0 0 14 6" />
      </>
    ),
    info: (
      <>
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v6m0-10v1" />
      </>
    ),
    network: (
      <>
        <rect x="8" y="3" width="8" height="5" rx="1" />
        <path d="M12 8v6M4 18v-4h16v4" />
        <rect x="1" y="18" width="6" height="4" rx="1" />
        <rect x="9" y="18" width="6" height="4" rx="1" />
        <rect x="17" y="18" width="6" height="4" rx="1" />
      </>
    ),
    terminal: (
      <>
        <rect x="2" y="4" width="20" height="16" rx="3" />
        <path d="m6 9 3 3-3 3m6 0h5" />
      </>
    ),
    close: (
      <>
        <path d="m6 6 12 12M6 18 18 6" />
      </>
    ),
    bolt: <path d="m13 2-9 12h7l-1 8 10-13h-7Z" />,
    folder: (
      <>
        <path d="M3 7h7l2 2h9v11H3ZM3 7V4h7l2 3h9v2" />
      </>
    ),
  };
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[name] || paths.info}
    </svg>
  );
}
