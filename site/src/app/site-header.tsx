import Link from "next/link";
import { HeaderBar } from "./header-bar";
import { RELEASES, VERSION } from "./links";

// The Aspis wordmark: "asp" in plain text, "is" on a lime highlight.
// `size` is a Tailwind text size class.
export function Logo({ size = "text-2xl" }: { size?: string }) {
  return (
    <span aria-label="Aspis" className={`font-display font-bold leading-none tracking-[-0.02em] ${size}`}>
      <span aria-hidden="true">
        asp<span className="ml-[0.05em] rounded-[0.22em] bg-lime px-[0.14em] pb-[0.04em] text-[#17171a]">is</span>
      </span>
    </span>
  );
}

export function SiteHeader() {
  return (
    <HeaderBar>
      <nav aria-label="Site" className="mx-auto flex h-14 max-w-[90rem] items-center gap-6 px-4 sm:px-6">
        <Link href="/" aria-label="Aspis home" className="flex items-center">
          <Logo />
        </Link>
        <ul className="flex items-center gap-1 text-sm text-muted">
          <li><Link className="rounded-md px-2.5 py-2 hover:bg-subtle hover:text-text" href="/docs">Docs</Link></li>
          <li className="hidden sm:block">
            <Link className="rounded-md px-2.5 py-2 hover:bg-subtle hover:text-text" href="/docs/getting-started/install">Install</Link>
          </li>
          <li className="hidden md:block">
            <Link className="rounded-md px-2.5 py-2 hover:bg-subtle hover:text-text" href="/docs/reference/asp">CLI reference</Link>
          </li>
        </ul>
        <div className="ml-auto flex items-center gap-3">
          <span className="hidden font-mono text-xs text-muted sm:inline">{VERSION}</span>
          <a
            href={RELEASES}
            className="inline-flex min-h-9 items-center rounded-md border border-border px-3.5 text-sm font-medium text-text transition-colors duration-150 hover:border-lime"
          >
            Download
          </a>
        </div>
      </nav>
    </HeaderBar>
  );
}
