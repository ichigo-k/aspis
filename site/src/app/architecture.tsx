import { useId } from "react";

// A laptop talking to a server over your own SSH connection. No Aspis cloud
// in between. Animated: the laptop types a command, the server's lights blink,
// and packets cross the link in both directions. (With "reduce motion" on, the
// global rule in globals.css stops all of it and the drawing just sits still.)
//
// There are two layouts of the same drawing: side by side on wider screens, and
// stacked (laptop above server) on phones, where the wide one would shrink the
// labels too small to read.

const TITLE = "How Aspis connects";
const DESC =
  "A laptop running asp connects over your own SSH connection to a server running aspd. There is no Aspis cloud in between.";

// Shared paint: a soft top-lit body for the hardware, a lime glow for lights
// and packets, and a fade at both ends of the link. Ids are per drawing,
// because both layouts are in the page at once.
function Defs({ id }: { id: string }) {
  return (
    <defs>
      <linearGradient id={`${id}-body`} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stopColor="#1c1c21" />
        <stop offset="1" stopColor="#111114" />
      </linearGradient>
      <linearGradient id={`${id}-screen`} x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stopColor="#0b0d06" />
        <stop offset="1" stopColor="#000000" />
      </linearGradient>
      <filter id={`${id}-glow`} x="-200%" y="-200%" width="500%" height="500%">
        <feGaussianBlur stdDeviation="2.5" result="b" />
        <feMerge>
          <feMergeNode in="b" />
          <feMergeNode in="SourceGraphic" />
        </feMerge>
      </filter>
      <filter id={`${id}-shadow`} x="-20%" y="-20%" width="140%" height="160%">
        <feDropShadow dx="0" dy="10" stdDeviation="10" floodColor="#000" floodOpacity="0.6" />
      </filter>
    </defs>
  );
}

// Drawn with its own coordinates: x 30..250, y 50..184.
function Laptop({ id }: { id: string }) {
  return (
    <g filter={`url(#${id}-shadow)`}>
      <rect x="50" y="50" width="180" height="118" rx="10" fill={`url(#${id}-body)`} className="stroke-border" strokeWidth="1.5" />
      <rect x="60" y="60" width="160" height="98" rx="5" fill={`url(#${id}-screen)`} />

      {/* a command being typed: prompt, asp, subcommand, argument */}
      <rect x="72" y="74" width="7" height="6" rx="2" className="fill-code-muted" />
      <g className="typeline">
        <rect x="84" y="74" width="24" height="6" rx="2" className="fill-lime" />
        <rect x="112" y="74" width="18" height="6" rx="2" fill="#ffb86c" />
        <rect x="134" y="74" width="30" height="6" rx="2" className="fill-code-text" opacity="0.8" />
      </g>
      {/* its output */}
      <rect x="72" y="92" width="112" height="5" rx="2" className="fill-code-muted typeline" opacity="0.7" style={{ animationDelay: "0.5s" }} />
      <rect x="72" y="105" width="84" height="5" rx="2" className="fill-code-muted typeline" opacity="0.5" style={{ animationDelay: "0.9s" }} />
      <rect x="72" y="118" width="98" height="5" rx="2" className="fill-code-muted typeline" opacity="0.5" style={{ animationDelay: "1.3s" }} />
      {/* the cursor */}
      <rect x="72" y="132" width="7" height="11" className="fill-code-text" style={{ animation: "blink 1.1s steps(1) infinite" }} opacity="0.85" />
      {/* connected light */}
      <circle cx="208" cy="70" r="3.5" className="fill-lime led" filter={`url(#${id}-glow)`} />

      {/* keyboard base */}
      <path
        d="M30 168H250L243 180Q241 184 237 184H43Q39 184 37 180Z"
        fill={`url(#${id}-body)`}
        className="stroke-border"
        strokeWidth="1.5"
        strokeLinejoin="round"
      />
      <rect x="116" y="168" width="48" height="4" rx="2" className="fill-border" />
    </g>
  );
}

// Drawn with its own coordinates: x 470..620, y 40..199.
function Server({ id }: { id: string }) {
  return (
    <g filter={`url(#${id}-shadow)`}>
      <rect x="470" y="40" width="150" height="152" rx="10" fill={`url(#${id}-body)`} className="stroke-border" strokeWidth="1.5" />
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <rect x="482" y={52 + i * 46} width="126" height="38" rx="6" fill={`url(#${id}-screen)`} className="stroke-border" strokeWidth="1" />
          <circle cx="499" cy={71 + i * 46} r="3.5" className="fill-lime led" filter={`url(#${id}-glow)`} style={{ animationDelay: `${i * 0.5}s` }} />
          <circle cx="513" cy={71 + i * 46} r="3.5" fill="#ffb86c" className="led" style={{ animationDelay: `${0.8 + i * 0.37}s` }} />
          {[0, 1, 2, 3, 4].map((v) => (
            <line key={v} x1={556 + v * 9} y1={61 + i * 46} x2={556 + v * 9} y2={80 + i * 46} className="stroke-border" strokeWidth="2" strokeLinecap="round" />
          ))}
        </g>
      ))}
      <rect x="490" y="192" width="16" height="7" rx="2" className="fill-border" />
      <rect x="584" y="192" width="16" height="7" rx="2" className="fill-border" />
    </g>
  );
}

// The link: a dim rail, a lime dashed flow on top of it, and glowing packets.
// Lime goes to the server, white comes back.
function Wire({ id, x1, y1, x2, y2, there, back }: { id: string; x1: number; y1: number; x2: number; y2: number; there: string; back: string }) {
  return (
    <g>
      {/* end caps where the cable plugs in */}
      <circle cx={x1} cy={y1} r="5" className="fill-subtle stroke-border" strokeWidth="1.5" />
      <circle cx={x2} cy={y2} r="5" className="fill-subtle stroke-border" strokeWidth="1.5" />
      <line x1={x1} y1={y1} x2={x2} y2={y2} strokeWidth="3" strokeLinecap="round" className="stroke-border" />
      <line
        x1={x1}
        y1={y1}
        x2={x2}
        y2={y2}
        strokeWidth="3"
        strokeLinecap="round"
        strokeDasharray="10 14"
        className="stroke-lime"
        style={{ animation: "dash 1.2s linear infinite" }}
        opacity="0.5"
      />
      <g filter={`url(#${id}-glow)`}>
        <circle cx={x1} cy={y1} r="4.5" className={`fill-lime ${there}`} />
        <circle cx={x1} cy={y1} r="4.5" className={`fill-lime ${there}`} style={{ animationDelay: "1.2s" }} />
        <circle cx={x2} cy={y2} r="4.5" className={`fill-text ${back}`} style={{ animationDelay: "0.6s" }} />
        <circle cx={x2} cy={y2} r="4.5" className={`fill-text ${back}`} style={{ animationDelay: "1.8s" }} />
      </g>
    </g>
  );
}

export function Architecture() {
  const uid = useId().replace(/:/g, "");
  const w = `${uid}w`;
  const m = `${uid}m`;
  return (
    <>
      {/* wider screens: side by side */}
      <svg viewBox="0 0 680 290" role="img" aria-labelledby={`${w}-t ${w}-d`} className="hidden w-full sm:block">
        <title id={`${w}-t`}>{TITLE}</title>
        <desc id={`${w}-d`}>{DESC}</desc>
        <Defs id={w} />
        <Laptop id={w} />
        <Server id={w} />
        <Wire id={w} x1={232} y1={110} x2={468} y2={110} there="packet-r" back="packet-l" />
        <text x="350" y="90" textAnchor="middle" className="fill-text font-mono text-[13px]">
          your SSH connection
        </text>

        <text x="140" y="222" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">asp</text>
        <text x="140" y="246" textAnchor="middle" className="fill-muted text-[14px]">your laptop</text>
        <text x="545" y="228" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">aspd</text>
        <text x="545" y="252" textAnchor="middle" className="fill-muted text-[14px]">your server</text>
        <text x="340" y="278" textAnchor="middle" className="fill-muted text-[14px]">No Aspis cloud in between</text>
      </svg>

      {/* phones: stacked, laptop on top */}
      <svg viewBox="0 0 360 600" role="img" aria-labelledby={`${m}-t ${m}-d`} className="mx-auto w-full max-w-sm sm:hidden">
        <title id={`${m}-t`}>{TITLE}</title>
        <desc id={`${m}-d`}>{DESC}</desc>
        <Defs id={m} />
        <g transform="translate(40 -40)">
          <Laptop id={m} />
        </g>
        <text x="180" y="172" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">asp</text>
        <text x="180" y="196" textAnchor="middle" className="fill-muted text-[15px]">your laptop</text>

        <Wire id={m} x1={180} y1={214} x2={180} y2={320} there="packet-d" back="packet-u" />
        <text x="198" y="272" className="fill-text font-mono text-[14px]">your SSH</text>
        <text x="198" y="290" className="fill-text font-mono text-[14px]">connection</text>

        <g transform="translate(-365 290)">
          <Server id={m} />
        </g>
        <text x="180" y="518" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">aspd</text>
        <text x="180" y="542" textAnchor="middle" className="fill-muted text-[15px]">your server</text>
        <text x="180" y="580" textAnchor="middle" className="fill-muted text-[15px]">No Aspis cloud in between</text>
      </svg>
    </>
  );
}
