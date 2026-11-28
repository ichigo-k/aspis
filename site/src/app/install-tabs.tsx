"use client";

import { useState } from "react";
import { CopyButton } from "./copy-button";

const BASE = "https://github.com/ichigo-k/aspis-releases/releases/latest/download";

const tabs = [
  { id: "unix", label: "macOS / Linux", prompt: "$", cmd: `curl -fsSL ${BASE}/install.sh | sh` },
  { id: "win", label: "Windows", prompt: "PS>", cmd: `irm ${BASE}/install.ps1 | iex` },
] as const;

export function InstallTabs() {
  const [active, setActive] = useState<(typeof tabs)[number]["id"]>("unix");
  const tab = tabs.find((t) => t.id === active)!;

  return (
    <div>
      <div role="tablist" aria-label="Your system" className="mb-2 flex gap-4 text-sm">
        {tabs.map((t) => (
          <button
            key={t.id}
            role="tab"
            type="button"
            id={`tab-${t.id}`}
            aria-selected={t.id === active}
            aria-controls="install-panel"
            onClick={() => setActive(t.id)}
            className={`min-h-9 border-b-2 transition-colors duration-150 ${
              t.id === active ? "border-accent text-text" : "border-transparent text-muted hover:text-text"
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div
        role="tabpanel"
        id="install-panel"
        aria-labelledby={`tab-${tab.id}`}
        className="flex items-center gap-2 rounded-xl border border-line bg-surface p-1.5 pl-4"
      >
        <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap py-2 font-mono text-sm [scrollbar-width:none] [mask-image:linear-gradient(to_right,black_85%,transparent)]">
          <span className="select-none text-accent">{tab.prompt} </span>
          {tab.cmd}
        </code>
        <CopyButton text={tab.cmd} label="Copy install" primary />
      </div>
      <p className="mt-2 text-xs text-muted">Installs the asp client. No sudo. Checks the download first.</p>
    </div>
  );
}
