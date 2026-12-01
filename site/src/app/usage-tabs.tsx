"use client";

import { useId, useState } from "react";
import { helpOutput, serversOutput, usageOutput } from "./captured";
import { highlightShell } from "./highlight";

// Real output from the built asp program (see captured.ts), shown in a
// terminal window. Tabs switch between three captures.
const tabs = [
  { id: "help", label: "asp help", title: "asp help", text: helpOutput },
  { id: "servers", label: "Save servers", title: "asp add · ls · rm", text: serversOutput },
  { id: "usage", label: "Wrong arguments", title: "asp share", text: usageOutput },
] as const;

function Line({ line }: { line: string }) {
  if (line.startsWith("$ ")) {
    return (
      <span className="block">
        <span className="mr-2 select-none text-code-muted">$</span>
        {highlightShell(line.slice(2))}
      </span>
    );
  }
  // asp help: group titles in lime, command names in the command colour.
  if (/^[A-Z][A-Za-z ]+:$/.test(line)) return <span className="mt-3 block text-tok-cmd">{line}</span>;
  const m = line.match(/^( {2})(\S+)(.*)$/);
  if (m) {
    return (
      <span className="block">
        {m[1]}
        <span className="text-tok-sub">{m[2]}</span>
        <span className="text-code-text">{m[3]}</span>
      </span>
    );
  }
  return <span className="block text-code-text">{line || " "}</span>;
}

export function UsageTabs() {
  const [active, setActive] = useState<(typeof tabs)[number]["id"]>("servers");
  const uid = useId();
  const tab = tabs.find((t) => t.id === active)!;

  return (
    <div>
      <div role="tablist" aria-label="Real asp output" className="mb-4 flex flex-wrap gap-2">
        {tabs.map((t) => (
          <button
            key={t.id}
            role="tab"
            type="button"
            id={`${uid}-tab-${t.id}`}
            aria-selected={t.id === active}
            aria-controls={`${uid}-panel`}
            onClick={() => setActive(t.id)}
            className={`min-h-10 cursor-pointer rounded-full border px-4 text-sm transition-colors duration-150 ${
              t.id === active
                ? "border-[#17171a] bg-[#17171a] font-medium text-lime"
                : "border-[#17171a]/35 font-medium text-[#17171a] hover:border-[#17171a]"
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      <figure className="overflow-hidden rounded-xl border border-[#17171a] bg-code-bg shadow-2xl shadow-black/40">
        <div className="flex items-center gap-3 border-b border-white/10 px-4 py-2.5">
          <span className="flex items-center gap-2" aria-hidden="true">
            <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
            <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
            <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
          </span>
          <span className="mx-auto font-mono text-xs text-code-muted">{tab.title}</span>
          <span className="w-10" aria-hidden="true" />
        </div>
        <pre
          role="tabpanel"
          id={`${uid}-panel`}
          aria-labelledby={`${uid}-tab-${tab.id}`}
          tabIndex={0}
          className="side-scroll max-h-[26rem] min-h-[18rem] overflow-auto px-4 py-4 font-mono text-[13px] leading-6 text-code-text"
        >
          <code key={tab.id} className="block animate-[rise_.4s_ease-out]">
            {tab.text.split("\n").map((l, i) => (
              <Line key={i} line={l} />
            ))}
          </code>
        </pre>
        <figcaption className="border-t border-white/10 px-4 py-2 font-mono text-[11px] text-code-muted">
          Real output from asp v0.1.0, captured from the built program. Hosts are documentation addresses.
        </figcaption>
      </figure>
    </div>
  );
}
