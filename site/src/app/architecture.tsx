// A laptop talking to a server over your own SSH connection. No Aspis cloud
// in between. Animated: the laptop types a command, the server's lights blink,
// and packets cross the link in both directions. (With "reduce motion" on, the
// global rule in globals.css stops all of it and the drawing just sits still.)
//
// There are two layouts of the same drawing: side by side on wider screens, and
// stacked (laptop above server) on phones, where the wide one would shrink the
// labels too small to read.

const ARIA =
  "A laptop running asp connects over your own SSH connection to a server running aspd. There is no Aspis cloud in between.";

// Drawn with its own coordinates: x 30..250, y 50..184.
function Laptop() {
  return (
    <g>
      <rect x="50" y="50" width="180" height="118" rx="10" className="fill-subtle stroke-border" strokeWidth="1.5" />
      <rect x="60" y="60" width="160" height="98" rx="5" className="fill-code-bg" />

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
      <circle cx="208" cy="70" r="3.5" className="fill-lime led" />

      {/* keyboard base */}
      <path
        d="M30 168H250L243 180Q241 184 237 184H43Q39 184 37 180Z"
        className="fill-subtle stroke-border"
        strokeWidth="1.5"
        strokeLinejoin="round"
      />
      <rect x="116" y="168" width="48" height="4" rx="2" className="fill-border" />
    </g>
  );
}

// Drawn with its own coordinates: x 470..620, y 40..199.
function Server() {
  return (
    <g>
      <rect x="470" y="40" width="150" height="152" rx="10" className="fill-subtle stroke-border" strokeWidth="1.5" />
      {[0, 1, 2].map((i) => (
        <g key={i}>
          <rect x="482" y={52 + i * 46} width="126" height="38" rx="6" className="fill-code-bg stroke-border" strokeWidth="1" />
          <circle cx="499" cy={71 + i * 46} r="3.5" className="fill-lime led" style={{ animationDelay: `${i * 0.5}s` }} />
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

export function Architecture() {
  return (
    <>
      {/* wider screens: side by side */}
      <svg viewBox="0 0 680 290" role="img" aria-label={ARIA} className="hidden w-full sm:block">
        <Laptop />
        <Server />

        <line x1="232" y1="110" x2="468" y2="110" strokeWidth="3" strokeLinecap="round" className="stroke-border" />
        <line
          x1="232"
          y1="110"
          x2="468"
          y2="110"
          strokeWidth="3"
          strokeDasharray="10 14"
          className="stroke-lime"
          style={{ animation: "dash 1.2s linear infinite" }}
          opacity="0.55"
        />
        {/* packets: lime going to the server, white coming back */}
        <circle cx="232" cy="110" r="5" className="fill-lime packet-r" />
        <circle cx="232" cy="110" r="5" className="fill-lime packet-r" style={{ animationDelay: "1.2s" }} />
        <circle cx="468" cy="110" r="5" className="fill-text packet-l" style={{ animationDelay: "0.6s" }} />
        <circle cx="468" cy="110" r="5" className="fill-text packet-l" style={{ animationDelay: "1.8s" }} />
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
      <svg viewBox="0 0 360 600" role="img" aria-label={ARIA} className="mx-auto w-full max-w-sm sm:hidden">
        <g transform="translate(40 -40)">
          <Laptop />
        </g>
        <text x="180" y="172" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">asp</text>
        <text x="180" y="196" textAnchor="middle" className="fill-muted text-[15px]">your laptop</text>

        <line x1="180" y1="214" x2="180" y2="320" strokeWidth="3" strokeLinecap="round" className="stroke-border" />
        <line
          x1="180"
          y1="214"
          x2="180"
          y2="320"
          strokeWidth="3"
          strokeDasharray="10 14"
          className="stroke-lime"
          style={{ animation: "dash 1.2s linear infinite" }}
          opacity="0.55"
        />
        <circle cx="180" cy="214" r="5" className="fill-lime packet-d" />
        <circle cx="180" cy="214" r="5" className="fill-lime packet-d" style={{ animationDelay: "1.2s" }} />
        <circle cx="180" cy="320" r="5" className="fill-text packet-u" style={{ animationDelay: "0.6s" }} />
        <circle cx="180" cy="320" r="5" className="fill-text packet-u" style={{ animationDelay: "1.8s" }} />
        <text x="198" y="272" className="fill-text font-mono text-[14px]">your SSH</text>
        <text x="198" y="290" className="fill-text font-mono text-[14px]">connection</text>

        <g transform="translate(-365 290)">
          <Server />
        </g>
        <text x="180" y="518" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">aspd</text>
        <text x="180" y="542" textAnchor="middle" className="fill-muted text-[15px]">your server</text>
        <text x="180" y="580" textAnchor="middle" className="fill-muted text-[15px]">No Aspis cloud in between</text>
      </svg>
    </>
  );
}
