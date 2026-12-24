import './SubDesign.css';

export const designs = {
  silver: ['#426b91', '#a8c9e6'],
  aurora: ['#007665', '#52e5c4'],
  sunset: ['#ae411c', '#ffab72'],
  circuit: ['#145ac4', '#73caff'],
  orchid: ['#843fa6', '#e4a5ff'],
  christmas: ['#00674d', '#ffcf77'],
  minimal: ['#28364a', '#dae3ee'],
} as const;
export type Design = keyof typeof designs;
export function getDesign(value?: string): Design {
  return value && Object.hasOwn(designs, value) ? (value as Design) : 'silver';
}

export function DesignArt({ design }: { design: Design }) {
  if (design === 'minimal') return null;
  return (
    <svg
      className="sub-design-art"
      aria-hidden="true"
      viewBox="0 0 640 280"
      preserveAspectRatio={design === 'christmas' ? 'none' : 'xMidYMid slice'}
      fill="none"
      stroke="currentColor"
    >
      {design === 'christmas' && (
        <g stroke="none">
          <path d="M0 5 Q160 60 320 5 Q480 60 640 5" stroke="#ce9d55" strokeWidth="2" />
          {Array.from({ length: 24 }, (_, i) => {
            const t = ((i % 12) + 0.5) / 12;
            const y = 5 + 110 * t * (1 - t);
            const color = ['#ffce65', '#ff5462', '#87f7cd'][i % 3];
            return (
              <g key={i} transform={`translate(${((i + 0.5) * 640) / 24} ${y})`} fill={color}>
                <circle cy="5" r="11" opacity=".18" />
                <ellipse cy="5" rx="3.7" ry="5.5" />
              </g>
            );
          })}
          <g className="sub-snow" fill="#fff">
            {Array.from({ length: 78 }, (_, i) => (
              <circle
                key={i}
                cx={(i * 137) % 640}
                cy={((i * i * 13 + i * 19) % 290) - 16}
                r={1 + (i % 3) * 0.55}
                opacity={0.24 + (i % 5) * 0.1}
              />
            ))}
          </g>
          <path d="M0 222 Q95 268 250 270 T640 218 V280 H0Z" fill="#cbfff1" opacity=".2" />
          {[
            [30, 252, 1.15],
            [78, 268, 0.76],
            [559, 265, 0.48],
            [608, 258, 0.99],
            [632, 272, 0.92],
          ].map(([x, y, k]) => (
            <g key={x} transform={`translate(${x} ${y}) scale(${k})`}>
              <path
                d="M0 -87 L-21 -48 H-12 L-29 -25 H-18 L-37 0 H37 L18 -25 H29 L12 -48 H21Z"
                fill="#087756"
              />
              <path
                d="M-21 -48 L0 -87 L21 -48 L6 -61 L0 -56 L-7 -64Z M-29 -25 L-13 -47 L-19 -31 L-7 -34Z"
                fill="#c6ffef"
              />
              <path
                d="M0 -99 L3 -92 L10 -92 L5 -87 L7 -80 L0 -84 L-7 -80 L-5 -87 L-10 -92 L-3 -92Z"
                fill="#ffd675"
              />
              <path
                d="M-15 -49 Q4 -41 16 -53 M-24 -28 Q0 -15 24 -30"
                stroke="#ffd675"
                strokeWidth="1.6"
              />
              <circle cx="-10" cy="-36" r="4" fill="#ff4656" />
              <circle cx="13" cy="-13" r="4" fill="#ff4656" />
            </g>
          ))}
        </g>
      )}
      {design === 'silver' && (
        <>
          <ellipse
            cx="320"
            cy="140"
            rx="270"
            ry="92"
            transform="rotate(-16 320 140)"
            opacity=".55"
            strokeWidth="3"
          />
          <circle cx="92" cy="218" r="20" fill="currentColor" />
          <circle cx="500" cy="32" r="10" fill="currentColor" />
        </>
      )}
      {design === 'aurora' &&
        Array.from({ length: 26 }, (_, i) => (
          <path
            key={i}
            opacity={0.14 + i / 90}
            strokeWidth="1.5"
            d={`M-20 ${70 + i * 5} C130 ${-100 + i * 11} 195 ${375 - i * 3} 390 ${145 + i * 4} S600 ${-30 + i * 3} 670 ${34 + i * 6}`}
          />
        ))}
      {design === 'sunset' && (
        <>
          <circle cx="520" cy="96" r="54" fill="currentColor" opacity=".55" stroke="none" />
          <path
            d="M0 130L72 82 195 179 295 130 405 199 550 122 640 146V280H0Z"
            fill="currentColor"
            opacity=".22"
            stroke="none"
          />
          <path
            d="M0 182Q130 115 289 210T640 155V280H0Z"
            fill="currentColor"
            opacity=".32"
            stroke="none"
          />
          <path d="M0 210Q137 152 288 227T640 184" strokeWidth="2" opacity=".6" />
        </>
      )}
      {design === 'circuit' &&
        [0, 1].map((i) => (
          <g key={i} transform={i ? 'translate(640 280) rotate(180)' : undefined} strokeWidth="2">
            {[0, 1, 2, 3, 4].map((j) => (
              <g key={j} transform={`translate(${-16 * j} ${24 * j})`}>
                <path d="M-5 36H120L160 76H200" />
                <circle cx="205" cy="76" r="5" fill="currentColor" />
              </g>
            ))}
          </g>
        ))}
      {design === 'orchid' &&
        [
          [50, 30],
          [586, 215],
        ].map(([x, y]) => (
          <g key={x} transform={`translate(${x} ${y})`}>
            {Array.from({ length: 15 }, (_, i) => (
              <ellipse
                key={i}
                rx="56"
                ry="150"
                cy="-58"
                transform={`rotate(${i * 24})`}
                opacity=".55"
              />
            ))}
          </g>
        ))}
    </svg>
  );
}
