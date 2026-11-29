"use client";

import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";

type Heading = { id: string; text: string; level: number };

const shown = (el: Element) => el.getClientRects().length > 0;

function visibleHeadings() {
  return [...document.querySelectorAll<HTMLElement>("#content .doc h2[id], #content .doc h3[id]")].filter(shown);
}

// Hidden pages can have headings with the same ids, so a plain #hash link
// could scroll to the wrong one. Find the one on the visible page.
function visibleById(id: string) {
  return [...document.querySelectorAll<HTMLElement>("#content [id]")].find((el) => el.id === id && shown(el));
}

// "On this page": the h2 and h3 headings (with ids) of the current page,
// with the one you are reading highlighted.
export function Toc() {
  const pathname = usePathname();
  const [headings, setHeadings] = useState<Heading[]>([]);
  const [current, setCurrent] = useState("");
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    // Next keeps the last few pages you visited in the document, hidden with
    // display:none. Only headings you can see belong to this page.
    let els: HTMLElement[] = [];
    const collect = () => {
      els = visibleHeadings();
      setHeadings(els.map((el) => ({ id: el.id, text: el.textContent ?? "", level: el.tagName === "H2" ? 2 : 3 })));
    };

    // The current heading is the last one that has scrolled above 120px
    // from the top of the screen (or the first, before any has).
    const update = () => {
      let id = els[0]?.id ?? "";
      for (const el of els) {
        if (el.getBoundingClientRect().top <= 120) id = el.id;
        else break;
      }
      setCurrent(id);
    };
    const first = window.setTimeout(() => {
      collect();
      update();
    }, 0);
    // Once more shortly after, in case the new page rendered late.
    const second = window.setTimeout(() => {
      collect();
      update();
    }, 250);
    window.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);
    return () => {
      window.clearTimeout(first);
      window.clearTimeout(second);
      window.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
    };
  }, [pathname]);

  // Keep the highlighted heading visible when the list is taller than the screen.
  useEffect(() => {
    const box = boxRef.current;
    const link = box?.querySelector<HTMLElement>(`a[href="#${CSS.escape(current)}"]`);
    if (!box || !link) return;
    const top = link.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop;
    if (top < box.scrollTop + 40) box.scrollTop = Math.max(0, top - 40);
    else if (top + link.offsetHeight > box.scrollTop + box.clientHeight - 40) {
      box.scrollTop = top + link.offsetHeight - box.clientHeight + 40;
    }
  }, [current]);

  if (headings.length < 2) return <aside className="hidden w-56 shrink-0 xl:block" />;

  return (
    <aside aria-label="On this page" className="hidden w-56 shrink-0 xl:block">
      <div ref={boxRef} className="side-scroll sticky top-22 max-h-[calc(100vh-7rem)] overflow-y-auto pr-2">
        <p className="mb-3 text-xs font-semibold uppercase tracking-wider text-muted">On this page</p>
        <ul className="space-y-1.5 border-l border-border text-sm">
          {headings.map((h) => (
            <li key={h.id}>
              <a
                href={`#${h.id}`}
                onClick={(e) => {
                  const target = visibleById(h.id);
                  if (!target) return;
                  e.preventDefault();
                  target.scrollIntoView();
                  history.replaceState(null, "", `#${h.id}`);
                }}
                className={`-ml-px block border-l-2 py-0.5 ${h.level === 3 ? "pl-6" : "pl-3"} ${
                  current === h.id ? "border-accent text-text" : "border-transparent text-muted hover:text-text"
                }`}
              >
                {h.text}
              </a>
            </li>
          ))}
        </ul>
      </div>
    </aside>
  );
}
