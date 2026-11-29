"use client";

import { useEffect, useRef, useState } from "react";
import { highlightShell } from "./highlight";

// A tall section with a pinned panel. As you scroll through it, the story
// moves on: session starts, connection drops, asp brings you back. The
// terminal text is an example; the two asp messages are the real ones.
const steps = [
  { title: "You start a session.", body: "asp new web deploy runs your shell on the server, not on your laptop." },
  { title: "The connection drops.", body: "Wi-Fi dies or the lid closes. Your shell keeps running right where it is." },
  { title: "asp brings you back.", body: "It retries on its own and puts you back in the same session. Nothing restarts." },
];

const term: { min: number; text: string; cls: string; prompt?: boolean }[] = [
  { min: 0, text: "asp new web deploy", cls: "", prompt: true },
  { min: 0, text: "To detach, press Ctrl-b then d. The session keeps running on the server.", cls: "text-code-muted" },
  { min: 0, text: "./migrate.sh", cls: "", prompt: true },
  { min: 0, text: "migrating 1,204 rows … 38%", cls: "text-code-text" },
  { min: 1, text: "asp: connection lost, retrying in 1s (try 1/30)", cls: "text-warn" },
  { min: 1, text: "asp: connection lost, retrying in 1s (try 2/30)", cls: "text-warn" },
  { min: 2, text: "migrating 1,204 rows … 100%", cls: "text-ok" },
];

export function ScrollStory() {
  const section = useRef<HTMLElement>(null);
  const [p, setP] = useState(0);

  useEffect(() => {
    const update = () => {
      const el = section.current;
      if (!el) return;
      const r = el.getBoundingClientRect();
      const span = r.height - window.innerHeight;
      const v = span > 0 ? Math.min(1, Math.max(0, -r.top / span)) : 0;
      setP(Math.round(v * 100) / 100);
    };
    update();
    window.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);
    return () => {
      window.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
    };
  }, []);

  const stage = p < 0.34 ? 0 : p < 0.68 ? 1 : 2;
  const lineColor = (s: number) => (stage >= s ? "stroke-ok" : "stroke-border");

  return (
    <section ref={section} aria-labelledby="story-title" className="relative h-[320vh] border-y border-border">
      <div className="sticky top-14 flex h-[calc(100svh-3.5rem)] items-center overflow-hidden">
        <div className="mx-auto grid w-full max-w-6xl items-center gap-8 px-4 sm:px-6 lg:grid-cols-[1fr_1.1fr] lg:gap-14">
          <div>
            <p className="fx-copy font-mono text-xs uppercase tracking-widest text-accent">Scroll</p>
            <h2 id="story-title" className="fx-copy mt-3 text-3xl font-bold leading-tight tracking-tight sm:text-5xl">
              Your Wi-Fi dies.
              <br />
              <span className="text-muted">Your work doesn&apos;t.</span>
            </h2>

            <ol className="fx-copy relative mt-8 space-y-6 border-l border-border pl-6">
              <span
                aria-hidden="true"
                className="absolute -left-px top-0 w-px bg-lime transition-[height] duration-300 ease-out"
                style={{ height: `${Math.max(8, p * 100)}%` }}
              />
              {steps.map((s, i) => (
                <li
                  key={s.title}
                  aria-current={stage === i ? "step" : undefined}
                  className={`${stage === i ? "" : "hidden lg:block"} transition-opacity duration-500 ${
                    stage === i ? "opacity-100" : "opacity-35"
                  }`}
                >
                  <p className="font-mono text-xs text-accent">0{i + 1}</p>
                  <p className="mt-1 text-lg font-semibold">{s.title}</p>
                  <p className="mt-1 max-w-md leading-relaxed text-muted">{s.body}</p>
                </li>
              ))}
            </ol>
          </div>

          <figure className="overflow-hidden rounded-xl border border-border bg-code-bg shadow-2xl shadow-black/60">
            <div className="flex items-center gap-4 border-b border-white/10 px-4 py-3">
              <span className="shrink-0 font-mono text-[11px] uppercase tracking-widest text-code-muted">Link</span>
              <svg aria-hidden="true" viewBox="0 0 420 20" preserveAspectRatio="none" className="h-4 w-full">
                <line x1="0" y1="10" x2="150" y2="10" strokeWidth="3" className="stroke-ok" />
                <polyline
                  points="150,10 165,17 255,17 270,10"
                  fill="none"
                  strokeWidth="3"
                  strokeDasharray={stage === 1 ? "5 4" : undefined}
                  className={`transition-[stroke] duration-500 ${stage === 0 ? "stroke-border" : stage === 1 ? "stroke-warn" : "stroke-ok"}`}
                />
                <line x1="270" y1="10" x2="420" y2="10" strokeWidth="3" className={`transition-[stroke] duration-500 ${lineColor(2)}`} />
              </svg>
              <span
                className={`hidden shrink-0 font-mono text-[11px] transition-colors duration-300 sm:inline ${
                  stage === 1 ? "text-warn" : "text-ok"
                }`}
              >
                {stage === 1 ? "lost" : stage === 2 ? "back" : "up"}
              </span>
            </div>
            <pre className="min-h-[260px] overflow-x-auto px-4 py-4 font-mono text-[13px] leading-7">
              <code>
                {term.map((t) => (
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
                <span className={`block transition-opacity duration-500 ${stage === 2 ? "opacity-100" : "opacity-0"}`}>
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
        </div>
      </div>
    </section>
  );
}
