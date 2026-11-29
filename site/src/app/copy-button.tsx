"use client";

import { useState } from "react";

// Copies text and says so for 1.5 s. If the clipboard is blocked, it says
// that instead, so the user knows to select the text by hand.
export function CopyButton({ text, label = "Copy" }: { text: string; label?: string }) {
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
      aria-label={label}
      className="inline-flex min-h-8 shrink-0 cursor-pointer items-center gap-1.5 rounded-md border border-white/15 px-2.5 text-xs text-code-muted transition-colors duration-150 hover:border-white/40 hover:text-code-text"
    >
      <svg aria-hidden="true" viewBox="0 0 16 16" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="1.5">
        {state === "done" ? (
          <path d="M3 8.5 6.5 12 13 4.5" strokeWidth="2" />
        ) : (
          <>
            <rect x="5.5" y="5.5" width="8" height="8" rx="1" />
            <path d="M3 10.5V3h7.5" />
          </>
        )}
      </svg>
      <span aria-live="polite">{state === "done" ? "Copied" : state === "fail" ? "Select it" : "Copy"}</span>
    </button>
  );
}
