import type { ReactNode } from "react";

export default function AuthLayout({ children }: { readonly children: ReactNode }) {
  return (
    <main className="studio-entry">
      <div className="studio-brand">
        <svg viewBox="0 0 640 860" preserveAspectRatio="xMidYMax slice" fill="none" aria-hidden="true">
          <defs>
            <linearGradient id="fold-edge" x1="0" y1="0" x2="1" y2="1">
              <stop stopColor="#ffd3a1" /><stop offset=".55" stopColor="#f96026" /><stop offset="1" stopColor="#522317" />
            </linearGradient>
          </defs>
          <path fill="url(#fold-edge)" d="M-60 890 448 328 228 890Z" />
          <path fill="#873219" d="M448 328 340 890H228Z" />
          <path fill="url(#fold-edge)" d="M232 890 707 425 720 910Z" />
          <g stroke="#ffbc99" strokeOpacity=".44">
            <path d="M-48 831 438 293 176 900M302 875 720 466" />
          </g>
        </svg>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src="/arnoex.svg" alt="" width={112} height={112} />
        <strong>Arnoex</strong>
      </div>
      {children}
    </main>
  );
}
