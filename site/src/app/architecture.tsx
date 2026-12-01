"use client";

import { useEffect, useId, useState, useSyncExternalStore } from "react";

// How Aspis fits: your laptop runs asp, your server runs aspd and holds the
// session, and the two talk over your own SSH connection. The drawing tells
// the roaming story on a loop:
//   - connected: packets travel the link both ways (SMIL along the curve)
//   - dropped: the flow stops, a break opens in the middle, the label says
//     "connection lost" and the laptop prints asp's retry line
//   - the session on the server keeps working the whole time, because the
//     shell lives there; then the link comes back
// The state is React state, so only one of the two states is ever drawn.
// With "reduce motion" on there is no loop and no packets: one still,
// connected frame.
//
// Two layouts of the same parts: side by side on wider screens, stacked on
// phones, where the wide one would shrink the labels too small to read.

const TITLE = "How Aspis connects";
const DESC =
  "A laptop running asp connects over your own SSH connection to a server running aspd, where your session runs. If the connection drops, the session keeps running and asp reconnects. There is no Aspis cloud in between.";

const CONNECTED_MS = 5500;
const DROPPED_MS = 2400;

const MOTION_QUERY = "(prefers-reduced-motion: reduce)";
function subscribe(cb: () => void) {
  const m = window.matchMedia(MOTION_QUERY);
  m.addEventListener("change", cb);
  return () => m.removeEventListener("change", cb);
}
// false on the server and during hydration: motion starts once we know it
// is allowed.
function useMotionOK() {
  return useSyncExternalStore(
    subscribe,
    () => !window.matchMedia(MOTION_QUERY).matches,
    () => false,
  );
}

// true while the link is "dropped". Always false without motion.
function useDropCycle(motion: boolean) {
  const [dropped, setDropped] = useState(false);
  useEffect(() => {
    if (!motion) return;
    let t = 0;
    const drop = () => {
      setDropped(true);
      t = window.setTimeout(connect, DROPPED_MS);
    };
    const connect = () => {
      setDropped(false);
      t = window.setTimeout(drop, CONNECTED_MS);
    };
    t = window.setTimeout(drop, CONNECTED_MS);
    return () => window.clearTimeout(t);
  }, [motion]);
  return motion && dropped;
}

// 12.5 units: still at least 12px on a phone, where the stacked drawing is
// shown at about 1:1.
const mono = "font-mono text-[12.5px]";
const WARN = "#fcd34d";

// Laptop with a live terminal. Own coordinates: x 8..252, y 36..196.
function Laptop({ dropped }: { dropped: boolean }) {
  return (
    <g>
      <rect x="20" y="36" width="220" height="144" rx="12" className="fill-subtle stroke-border" strokeWidth="1.5" />
      <rect x="28" y="44" width="204" height="128" rx="7" className="fill-code-bg" />
      {[40, 50, 60].map((cx) => (
        <circle key={cx} cx={cx} cy="56" r="3" fill="rgb(255 255 255 / 0.15)" />
      ))}

      <text x="40" y="82" className={mono}>
        <tspan className="fill-code-muted">{"$ "}</tspan>
        <tspan className="fill-lime">asp</tspan>
        <tspan fill="#ffb86c">{" new"}</tspan>
        <tspan className="fill-code-text">{" web work"}</tspan>
      </text>
      <text x="40" y="100" className={mono}>
        <tspan className="fill-code-muted">{"$ "}</tspan>
        <tspan className="fill-code-text">./migrate.sh</tspan>
      </text>
      <text x="40" y="118" className={`${mono} fill-code-muted`}>
        migrating 1,204 rows …
      </text>

      {/* status line: one or the other, never both */}
      {dropped ? (
        <text x="40" y="149" className={mono} fill={WARN}>
          retrying in 1s (try 1/30)
        </text>
      ) : (
        <g>
          <circle cx="43" cy="145" r="3" className="fill-lime" />
          <text x="52" y="149" className={`${mono} fill-lime`}>
            connected
          </text>
        </g>
      )}

      {/* keyboard base */}
      <path
        d="M8 180H252L246 192Q244 196 240 196H20Q16 196 14 192Z"
        className="fill-subtle stroke-border"
        strokeWidth="1.5"
        strokeLinejoin="round"
      />
      <rect x="106" y="180" width="48" height="4" rx="2" className="fill-border" />
    </g>
  );
}

// Server that holds the session. Own coordinates: x 500..680, y 36..204.
function Server({ motion }: { motion: boolean }) {
  return (
    <g>
      <rect x="500" y="36" width="180" height="162" rx="12" className="fill-subtle stroke-border" strokeWidth="1.5" />

      {/* the session: it keeps working through the drop */}
      <rect x="512" y="48" width="156" height="66" rx="8" className="fill-code-bg stroke-border" strokeWidth="1" />
      <circle cx="527" cy="64" r="3" className="fill-lime led" />
      <text x="536" y="68" className={`${mono} fill-code-text`}>
        session: work
      </text>
      <text x="524" y="88" className={`${mono} fill-code-muted`}>
        migrate.sh
      </text>
      <rect x="524" y="96" width="132" height="6" rx="3" className="fill-border" />
      {motion ? (
        // a busy bar sliding along the track: the job is running
        <rect x="524" y="96" width="40" height="6" rx="3" className="fill-lime">
          <animate attributeName="x" values="524;616;524" dur="2.4s" repeatCount="indefinite" />
        </rect>
      ) : (
        <rect x="524" y="96" width="80" height="6" rx="3" className="fill-lime" />
      )}

      {[124, 160].map((y, i) => (
        <g key={y}>
          <rect x="512" y={y} width="156" height="26" rx="6" className="fill-code-bg stroke-border" strokeWidth="1" />
          <circle cx="526" cy={y + 13} r="3" className="fill-lime led" style={{ animationDelay: `${0.6 + i * 0.5}s` }} />
          <circle cx="538" cy={y + 13} r="3" fill="#ffb86c" className="led" style={{ animationDelay: `${1.1 + i * 0.4}s` }} />
          {[0, 1, 2, 3, 4].map((v) => (
            <line key={v} x1={612 + v * 9} y1={y + 7} x2={612 + v * 9} y2={y + 19} className="stroke-border" strokeWidth="2" strokeLinecap="round" />
          ))}
        </g>
      ))}
      <rect x="518" y="198" width="18" height="6" rx="2" className="fill-border" />
      <rect x="644" y="198" width="18" height="6" rx="2" className="fill-border" />
    </g>
  );
}

// The SSH link along path `d`, with its midpoint (mx, my) for the break.
function Link({
  id,
  d,
  mx,
  my,
  motion,
  dropped,
}: {
  id: string;
  d: string;
  mx: number;
  my: number;
  motion: boolean;
  dropped: boolean;
}) {
  const path = `${id}-link`;
  return (
    <g>
      <path id={path} d={d} fill="none" strokeWidth="3" strokeLinecap="round" className="stroke-border" />
      {dropped ? (
        // the drop: a gap in the line with a cross in it
        <g>
          <circle cx={mx} cy={my} r="10" className="fill-code-bg" />
          <path
            d={`M${mx - 5} ${my - 5}L${mx + 5} ${my + 5}M${mx + 5} ${my - 5}L${mx - 5} ${my + 5}`}
            stroke={WARN}
            strokeWidth="2.5"
            strokeLinecap="round"
          />
        </g>
      ) : (
        <g>
          <path
            d={d}
            fill="none"
            strokeWidth="3"
            strokeLinecap="round"
            strokeDasharray="10 14"
            className="stroke-lime"
            style={{ animation: "dash 1.2s linear infinite" }}
            opacity="0.55"
          />
          {motion && (
            <>
              {/* lime: to the server. white: back to the laptop. */}
              {["0s", "-1.2s"].map((begin) => (
                <circle key={`r${begin}`} r="4.5" className="fill-lime">
                  <animateMotion dur="2.4s" begin={begin} repeatCount="indefinite">
                    <mpath href={`#${path}`} />
                  </animateMotion>
                </circle>
              ))}
              {["-0.6s", "-1.8s"].map((begin) => (
                <circle key={`l${begin}`} r="4.5" className="fill-text">
                  <animateMotion dur="2.4s" begin={begin} repeatCount="indefinite" keyPoints="1;0" keyTimes="0;1" calcMode="linear">
                    <mpath href={`#${path}`} />
                  </animateMotion>
                </circle>
              ))}
            </>
          )}
        </g>
      )}
    </g>
  );
}

// A cloud with a line through it: no Aspis cloud in between.
function NoCloud({ x, y }: { x: number; y: number }) {
  return (
    <g transform={`translate(${x} ${y})`} className="stroke-muted" fill="none" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
      <path d="M5 16h13a4.5 4.5 0 0 0 .6-8.96A6 6 0 0 0 7.2 6.4 4.8 4.8 0 0 0 5 16z" />
      <path d="M2 2l20 18" />
    </g>
  );
}

function LinkLabel({ x, y, dropped, anchor = "middle" }: { x: number; y: number; dropped: boolean; anchor?: "middle" | "start" }) {
  return dropped ? (
    <text x={x} y={y} textAnchor={anchor} className="font-mono text-[13px]" fill={WARN}>
      connection lost
    </text>
  ) : (
    <text x={x} y={y} textAnchor={anchor} className="fill-text font-mono text-[13px]">
      your SSH connection
    </text>
  );
}

export function Architecture() {
  const uid = useId().replace(/[^a-zA-Z0-9-]/g, "");
  const motion = useMotionOK();
  const dropped = useDropCycle(motion);
  const w = `${uid}w`;
  const m = `${uid}m`;
  return (
    <>
      {/* wider screens: side by side */}
      <svg viewBox="0 0 700 300" role="img" aria-labelledby={`${w}-t ${w}-d`} className="hidden w-full sm:block">
        <title id={`${w}-t`}>{TITLE}</title>
        <desc id={`${w}-d`}>{DESC}</desc>
        <Laptop dropped={dropped} />
        <Server motion={motion} />
        <Link id={w} d="M244 112C310 112 330 84 370 84C410 84 430 112 496 112" mx={370} my={84} motion={motion} dropped={dropped} />
        <LinkLabel x={370} y={60} dropped={dropped} />

        <text x="130" y="232" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">asp</text>
        <text x="130" y="254" textAnchor="middle" className="fill-muted text-[14px]">your laptop</text>
        <text x="590" y="236" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">aspd</text>
        <text x="590" y="258" textAnchor="middle" className="fill-muted text-[14px]">your server</text>

        <NoCloud x={262} y={270} />
        <text x="292" y="286" className="fill-muted text-[14px]">No Aspis cloud in between</text>
      </svg>

      {/* phones: stacked, laptop on top */}
      <svg viewBox="0 0 360 700" role="img" aria-labelledby={`${m}-t ${m}-d`} className="mx-auto w-full max-w-sm sm:hidden">
        <title id={`${m}-t`}>{TITLE}</title>
        <desc id={`${m}-d`}>{DESC}</desc>
        <g transform="translate(50 0)">
          <Laptop dropped={dropped} />
        </g>
        <text x="180" y="226" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">asp</text>
        <text x="180" y="248" textAnchor="middle" className="fill-muted text-[15px]">your laptop</text>

        <Link id={m} d="M180 262C180 312 214 320 214 340C214 360 180 368 180 416" mx={214} my={340} motion={motion} dropped={dropped} />
        <LinkLabel x={24} y={345} anchor="start" dropped={dropped} />

        <g transform="translate(-410 384)">
          <Server motion={motion} />
        </g>
        <text x="180" y="622" textAnchor="middle" className="fill-text font-mono text-[22px] font-bold">aspd</text>
        <text x="180" y="644" textAnchor="middle" className="fill-muted text-[15px]">your server</text>

        <NoCloud x={62} y={662} />
        <text x="92" y="679" className="fill-muted text-[15px]">No Aspis cloud in between</text>
      </svg>
    </>
  );
}
