"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { nav } from "./nav";

function Links({ pathname, onPick }: { pathname: string; onPick?: () => void }) {
  return (
    <div className="space-y-9">
      {nav.map((section) => (
        <div key={section.title}>
          <p className="mb-3 text-[11px] font-bold uppercase tracking-[0.08em] text-text">{section.title}</p>
          <ul className="border-l border-border">
            {section.items.map((item) => {
              const active = item.href === pathname;
              return (
                <li key={item.href}>
                  <Link
                    href={item.href}
                    onClick={onPick}
                    aria-current={active ? "page" : undefined}
                    className={`-ml-px block border-l py-1.5 pl-5 text-[15px] transition-colors duration-150 ${
                      active
                        ? "border-accent font-semibold text-text"
                        : "border-transparent text-muted hover:border-muted hover:text-text"
                    }`}
                  >
                    {item.title}
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </div>
  );
}

export function Sidebar() {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);

  return (
    <>
      {/* Phones and tablets: a menu button above the page. */}
      <div className="sticky top-14 z-30 -mx-4 border-b border-border bg-bg sm:-mx-6 lg:hidden">
        <button
          type="button"
          aria-expanded={open}
          aria-controls="docs-menu"
          onClick={() => setOpen((o) => !o)}
          className="flex min-h-11 w-full items-center gap-2 px-4 text-sm font-medium"
        >
          <svg aria-hidden="true" viewBox="0 0 16 16" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="1.5">
            {open ? <path d="M4 4l8 8M12 4l-8 8" /> : <path d="M2 4h12M2 8h12M2 12h12" />}
          </svg>
          Docs menu
        </button>
        {open && (
          <nav id="docs-menu" aria-label="Docs" className="max-h-[70vh] overflow-y-auto border-t border-border px-4 py-5 sm:px-6">
            <Links pathname={pathname} onPick={() => setOpen(false)} />
          </nav>
        )}
      </div>

      {/* Desktop: a sticky column. */}
      <nav
        aria-label="Docs"
        className="sticky top-14 hidden h-[calc(100vh-3.5rem)] w-64 shrink-0 overflow-y-auto border-r border-border py-8 pr-6 side-scroll lg:block"
      >
        <Links pathname={pathname} />
      </nav>
    </>
  );
}
