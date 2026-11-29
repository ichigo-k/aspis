"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";

// Cookie consent. The only cookie this site sets on its own is the one that
// remembers this choice ("aspis_consent"). Anything optional (analytics, say)
// must check hasConsent("analytics") first and stay off until it is true.

const COOKIE = "aspis_consent";
const DAYS = 180; // ask again after about six months
const OPEN_EVENT = "aspis:open-consent";

export type Consent = { v: 1; analytics: boolean; at: string };

export function getConsent(): Consent | null {
  try {
    const m = document.cookie.split("; ").find((c) => c.startsWith(`${COOKIE}=`));
    if (!m) return null;
    const parsed = JSON.parse(decodeURIComponent(m.slice(COOKIE.length + 1)));
    return parsed && parsed.v === 1 ? (parsed as Consent) : null;
  } catch {
    return null;
  }
}

export function hasConsent(kind: "analytics"): boolean {
  return getConsent()?.[kind] === true;
}

function save(analytics: boolean) {
  const value: Consent = { v: 1, analytics, at: new Date().toISOString() };
  const secure = location.protocol === "https:" ? "; Secure" : "";
  document.cookie = `${COOKIE}=${encodeURIComponent(JSON.stringify(value))}; Max-Age=${DAYS * 86400}; Path=/; SameSite=Lax${secure}`;
}

// A link or button anywhere can call this to reopen the banner.
export function CookieSettingsButton({ className }: { className?: string }) {
  return (
    <button type="button" className={className} onClick={() => window.dispatchEvent(new Event(OPEN_EVENT))}>
      Cookie settings
    </button>
  );
}

export function ConsentBanner() {
  const [open, setOpen] = useState(false);
  const [details, setDetails] = useState(false);
  const [analytics, setAnalytics] = useState(false);
  const [shown, setShown] = useState(false);
  const firstButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const t = window.setTimeout(() => {
      const c = getConsent();
      if (c) setAnalytics(c.analytics);
      else {
        setOpen(true);
      }
    }, 600);
    const reopen = () => {
      setAnalytics(getConsent()?.analytics ?? false);
      setDetails(true);
      setOpen(true);
    };
    window.addEventListener(OPEN_EVENT, reopen);
    return () => {
      window.clearTimeout(t);
      window.removeEventListener(OPEN_EVENT, reopen);
    };
  }, []);

  // Slide in after it is in the document, so the transition plays.
  useEffect(() => {
    if (!open) return;
    const t = window.setTimeout(() => setShown(true), 20);
    return () => window.clearTimeout(t);
  }, [open]);

  function choose(value: boolean) {
    save(value);
    setAnalytics(value);
    setShown(false);
    window.setTimeout(() => {
      setOpen(false);
      setDetails(false);
    }, 250);
  }

  if (!open) return null;

  return (
    <div
      role="dialog"
      aria-modal="false"
      aria-labelledby="consent-title"
      aria-describedby="consent-body"
      className={`fixed inset-x-3 bottom-3 z-50 max-w-md rounded-xl border border-border bg-subtle p-5 shadow-2xl shadow-black/60 transition-all duration-300 ease-out sm:inset-x-auto sm:bottom-5 sm:left-5 ${
        shown ? "translate-y-0 opacity-100" : "translate-y-6 opacity-0"
      }`}
    >
      <h2 id="consent-title" className="text-base font-semibold">
        Cookies and privacy
      </h2>
      <p id="consent-body" className="mt-2 text-sm leading-relaxed text-muted">
        This site uses one cookie to remember your choice here. It runs no ads and no tracking. You can allow optional
        analytics if we ever add them, or stay on essential only. Read the{" "}
        <Link href="/privacy" className="text-accent underline underline-offset-4">
          privacy policy
        </Link>
        .
      </p>

      {details && (
        <div className="mt-4 space-y-3 border-t border-border pt-4 text-sm">
          <div className="flex items-start justify-between gap-4">
            <div>
              <p className="font-medium">Essential</p>
              <p className="text-muted">Remembers this choice for about six months. Always on.</p>
            </div>
            <span className="mt-0.5 rounded-full border border-border px-2 py-0.5 text-xs text-muted">On</span>
          </div>
          <div className="flex items-start justify-between gap-4">
            <div>
              <p className="font-medium">Analytics</p>
              <p className="text-muted">None runs today. If one is added, it stays off until you turn it on.</p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={analytics}
              aria-label="Analytics cookies"
              onClick={() => setAnalytics((a) => !a)}
              className={`relative mt-0.5 h-6 w-11 shrink-0 cursor-pointer rounded-full border transition-colors duration-200 ${
                analytics ? "border-lime bg-lime" : "border-border bg-bg"
              }`}
            >
              <span
                className={`absolute left-0.5 top-0.5 h-4.5 w-4.5 rounded-full transition-transform duration-200 ${
                  analytics ? "translate-x-5 bg-[#17171a]" : "bg-muted"
                }`}
              />
            </button>
          </div>
        </div>
      )}

      <div className="mt-5 flex flex-wrap gap-2">
        {details ? (
          <button
            ref={firstButton}
            type="button"
            onClick={() => choose(analytics)}
            className="min-h-10 cursor-pointer rounded-md bg-lime px-4 text-sm font-medium text-[#17171a] hover:opacity-90"
          >
            Save choices
          </button>
        ) : (
          <>
            <button
              type="button"
              onClick={() => choose(true)}
              className="min-h-10 cursor-pointer rounded-md bg-lime px-4 text-sm font-medium text-[#17171a] hover:opacity-90"
            >
              Accept all
            </button>
            <button
              type="button"
              onClick={() => choose(false)}
              className="min-h-10 cursor-pointer rounded-md border border-border px-4 text-sm font-medium hover:border-muted"
            >
              Essential only
            </button>
            <button
              type="button"
              onClick={() => setDetails(true)}
              className="min-h-10 cursor-pointer rounded-md px-3 text-sm text-muted underline underline-offset-4 hover:text-text"
            >
              Customize
            </button>
          </>
        )}
      </div>
    </div>
  );
}
