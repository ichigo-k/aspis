"use client";

import { useState } from "react";
import { CommandLine } from "./copy-button";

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
      <div role="tablist" aria-label="Your system" className="mb-3 flex gap-1">
        {tabs.map((t) => (
          <button
            key={t.id}
            role="tab"
            type="button"
            id={`tab-${t.id}`}
            aria-selected={t.id === active}
            aria-controls="install-panel"
            onClick={() => setActive(t.id)}
            className={`min-h-11 rounded-md px-3 text-sm transition-colors duration-150 ${
              t.id === active ? "bg-raised text-text" : "text-muted hover:text-text"
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="install-panel" aria-labelledby={`tab-${tab.id}`}>
        <CommandLine cmd={tab.cmd} prompt={tab.prompt} />
      </div>
      <p className="mt-3 text-sm text-muted">
        No sudo, no admin. Checks the download before it installs.
      </p>
    </div>
  );
}
