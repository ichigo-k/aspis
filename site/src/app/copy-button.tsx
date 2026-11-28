"use client";

import { useState } from "react";

// Copies text and says so for 1.5 s. If the clipboard is blocked, it says
// that instead, so the user knows to select the text by hand.
export function CopyButton({ text, label = "Copy", primary = false }: { text: string; label?: string; primary?: boolean }) {
  const [state, setState] = useState<"idle" | "done" | "fail">("idle");

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setState("done");
    } catch {
      setState("fail");
    }
    setTimeout(() => setState("idle"), 1500);
  }

  return (
    <button
      type="button"
      onClick={copy}
      aria-label={`${label}: ${text}`}
      className={
        primary
          ? "shrink-0 min-h-11 min-w-24 rounded-md bg-accent px-4 text-sm font-medium text-accent-ink transition-opacity duration-150 hover:opacity-90"
          : "shrink-0 min-h-11 rounded-md border border-line px-3 font-mono text-xs text-muted transition-colors duration-150 hover:border-accent hover:text-text"
      }
    >
      <span aria-live="polite">
        {state === "done" ? "Copied" : state === "fail" ? "Select it" : label}
      </span>
    </button>
  );
}

export function CommandLine({ cmd, prompt = "$" }: { cmd: string; prompt?: string }) {
  return (
    <div className="flex items-center gap-3 rounded-lg border border-line bg-surface py-2 pl-4 pr-2">
      <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-sm">
        <span className="select-none text-muted">{prompt} </span>
        {cmd}
      </code>
      <CopyButton text={cmd} />
    </div>
  );
}
