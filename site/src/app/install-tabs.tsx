"use client";

import { useId, useState } from "react";
import { CopyButton } from "./copy-button";
import { highlightShell } from "./highlight";
import { BASE } from "./links";

const tabs = [
  { id: "unix", label: "macOS / Linux", prompt: "$", cmd: `curl -fsSL ${BASE}/install.sh | sh` },
  { id: "win", label: "Windows", prompt: "PS>", cmd: `irm ${BASE}/install.ps1 | iex` },
] as const;

export function InstallTabs() {
  const [active, setActive] = useState<(typeof tabs)[number]["id"]>("unix");
  const tab = tabs.find((t) => t.id === active)!;
  const uid = useId(); // the page has more than one of these, so ids must differ

  return (
    <div className="overflow-hidden rounded-lg border border-border bg-code-bg text-code-text">
      <div className="flex items-center justify-between gap-2 border-b border-white/10 py-1.5 pl-2 pr-1.5">
        <div role="tablist" aria-label="Your system" className="flex gap-1">
          {tabs.map((t) => (
            <button
              key={t.id}
              role="tab"
              type="button"
              id={`${uid}-tab-${t.id}`}
              aria-selected={t.id === active}
              aria-controls={`${uid}-panel`}
              onClick={() => setActive(t.id)}
              className={`min-h-8 cursor-pointer rounded-md px-3 text-xs transition-colors duration-150 ${
                t.id === active ? "bg-white/10 text-code-text" : "text-code-muted hover:text-code-text"
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
        <CopyButton text={tab.cmd} label="Copy install command" />
      </div>
      <pre
        role="tabpanel"
        id={`${uid}-panel`}
        aria-labelledby={`${uid}-tab-${tab.id}`}
        className="overflow-x-auto px-4 py-3 font-mono text-[13px] leading-6"
      >
        <code>
          <span className="mr-2 select-none text-code-muted">{tab.prompt}</span>
          {highlightShell(tab.cmd)}
        </code>
      </pre>
    </div>
  );
}
