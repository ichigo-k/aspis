"use client";

import { useEffect, useState } from "react";
import { highlightShell } from "./highlight";

// A small terminal for the first screen: a session starts, the connection
// drops, asp reconnects and the shell is back. It plays once and holds the
// last frame. With "reduce motion" it shows the last frame straight away.
// The terminal text is an example; the two asp messages are the real ones.
const lines: { min: number; text: string; cls: string; prompt?: boolean }[] = [
  { min: 0, text: "asp new web work", cls: "", prompt: true },
  { min: 0, text: "./migrate.sh", cls: "", prompt: true },
  { min: 0, text: "migrating 1,204 rows … 38%", cls: "text-code-text" },
  { min: 1, text: "asp: connection lost, retrying in 1s (try 1/30)", cls: "text-warn" },
  { min: 2, text: "asp: connection lost, retrying in 2s (try 2/30)", cls: "text-warn" },
  { min: 3, text: "migrating 1,204 rows … 100%", cls: "text-ok" },
];

const STAGE_AT = [0, 1500, 2600, 3900]; // ms at which stages 0 to 3 begin
const LAST = STAGE_AT.length - 1;

export function HeroTerminal() {
  const [stage, setStage] = useState(0);

  useEffect(() => {
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const timers = still
      ? [window.setTimeout(() => setStage(LAST), 0)]
      : STAGE_AT.slice(1).map((ms, i) => window.setTimeout(() => setStage(i + 1), ms));
    return () => timers.forEach((t) => window.clearTimeout(t));
  }, []);

  const status = stage === 0 ? "up" : stage === LAST ? "back" : "lost";
  const statusCls = stage === 0 || stage === LAST ? "text-ok" : "text-warn";

  return (
    <figure
      aria-label="Example terminal: a session survives a dropped connection"
      className="w-full overflow-hidden rounded-xl border border-border bg-code-bg text-left shadow-2xl shadow-black/60"
    >
      <div className="flex items-center justify-between border-b border-white/10 px-4 py-2.5">
        <span className="font-mono text-[11px] uppercase tracking-widest text-code-muted">Link</span>
        <span className={`font-mono text-[11px] transition-colors duration-300 ${statusCls}`}>{status}</span>
      </div>
      <pre className="min-h-[13.5rem] overflow-x-auto px-4 py-4 font-mono text-[13px] leading-7">
        <code>
          {lines.map((t) => (
            <span
              key={t.text}
              className={`block transition-[opacity,transform] duration-500 ${t.cls} ${
                stage >= t.min ? "translate-y-0 opacity-100" : "translate-y-2 opacity-0"
              }`}
            >
              {t.prompt ? (
                <>
                  <span className="mr-2 select-none text-code-muted">$</span>
                  {highlightShell(t.text)}
                </>
              ) : (
                t.text
              )}
            </span>
          ))}
          <span className={`block transition-opacity duration-500 ${stage === LAST ? "opacity-100" : "opacity-0"}`}>
            <span className="text-ok">you@web</span>
            <span className="text-code-muted">:~$ </span>
            <span className="cursor" aria-hidden="true" />
          </span>
        </code>
      </pre>
      <figcaption className="border-t border-white/10 px-4 py-2 font-mono text-[11px] text-code-muted">
        Example session. The two asp messages are the program&apos;s real wording.
      </figcaption>
    </figure>
  );
}
