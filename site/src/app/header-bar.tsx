"use client";

import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

// The top bar. On the home page it floats over the night sky with no
// background, and turns solid once you scroll. On every other page it is
// always solid and sticks to the top.
export function HeaderBar({ children }: { children: React.ReactNode }) {
  const home = usePathname() === "/";
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const update = () => setScrolled(window.scrollY > 24);
    update();
    window.addEventListener("scroll", update, { passive: true });
    return () => window.removeEventListener("scroll", update);
  }, []);

  const solid = !home || scrolled;

  return (
    <header
      className={`${home ? "fixed" : "sticky"} inset-x-0 top-0 z-40 border-b transition-[background-color,border-color,backdrop-filter] duration-300 ${
        solid ? "border-border bg-bg/90 backdrop-blur-md" : "border-transparent bg-transparent"
      }`}
    >
      {children}
    </header>
  );
}
