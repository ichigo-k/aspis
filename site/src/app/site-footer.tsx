import Link from "next/link";
import { CookieSettingsButton } from "./consent";
import { CopyButton } from "./copy-button";
import { BASE, REPO, RELEASES, VERSION } from "./links";
import { Logo } from "./site-header";

// To edit links, change this list. `ext` marks a link that leaves the site.
type FooterLink = { label: string; href: string; ext?: boolean };
const columns: { title: string; links: FooterLink[] }[] = [
  {
    title: "Product",
    links: [
      { label: "Install", href: "/docs/getting-started/install" },
      { label: "Quickstart", href: "/docs/getting-started/quickstart" },
      { label: "Dashboard", href: "/docs/dashboard" },
    ],
  },
  {
    title: "Docs",
    links: [
      { label: "Sessions", href: "/docs/sessions" },
      { label: "Sharing", href: "/docs/sharing" },
      { label: "Members", href: "/docs/members" },
      { label: "Shield", href: "/docs/shield" },
      { label: "Reference", href: "/docs/reference/asp" },
    ],
  },
  {
    title: "Project",
    links: [
      { label: "GitHub", href: REPO, ext: true },
      { label: "Releases", href: RELEASES, ext: true },
    ],
  },
  { title: "Legal", links: [{ label: "Privacy", href: "/privacy" }] },
];

// A fixed year: Next.js 16 refuses new Date() in a prerendered page.
const YEAR = 2026;

const linkClass =
  "inline-block rounded-sm py-1 text-muted transition-colors duration-150 hover:text-text focus-visible:text-text";

export function SiteFooter() {
  const install = `curl -fsSL ${BASE}/install.sh | sh`;
  return (
    <footer className="relative border-t border-border bg-black">
      <div className="mx-auto max-w-6xl px-4 py-12 sm:px-6">
        <div className="grid gap-10 lg:grid-cols-[minmax(0,1.2fr)_minmax(0,2fr)]">
          <div className="min-w-0">
            <Link href="/" aria-label="Aspis home" className="inline-flex rounded-sm">
              <Logo />
            </Link>
            <p className="mt-3 max-w-xs text-sm text-muted">SSH that stays connected. No cloud, just your servers.</p>
            <div className="mt-5 flex max-w-md items-center gap-2 rounded-lg border border-border bg-code-bg py-1.5 pl-3 pr-1.5">
              <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap font-mono text-xs leading-6 text-code-text">
                <span className="mr-2 select-none text-code-muted">$</span>
                {install}
              </code>
              <CopyButton text={install} label="Copy install command" />
            </div>
            <p className="mt-2 text-xs text-muted">
              On Windows? See the{" "}
              <Link className="rounded-sm underline hover:text-text" href="/docs/getting-started/install">
                install guide
              </Link>
              .
            </p>
          </div>
          <nav aria-label="Footer" className="grid grid-cols-2 gap-x-6 gap-y-8 text-sm sm:grid-cols-4">
            {columns.map((c) => (
              <div key={c.title}>
                <h2 className="font-mono text-xs uppercase tracking-wider text-text">{c.title}</h2>
                <ul className="mt-3 flex flex-col items-start">
                  {c.links.map((l) => (
                    <li key={l.label}>
                      {l.ext ? (
                        <a className={linkClass} href={l.href} target="_blank" rel="noopener noreferrer">
                          {l.label}
                          <span className="sr-only"> (opens in a new tab)</span>
                        </a>
                      ) : (
                        <Link className={linkClass} href={l.href}>
                          {l.label}
                        </Link>
                      )}
                    </li>
                  ))}
                  {c.title === "Legal" && (
                    <li>
                      <CookieSettingsButton className={`cursor-pointer ${linkClass}`} />
                    </li>
                  )}
                </ul>
              </div>
            ))}
          </nav>
        </div>
        <div className="mt-10 flex flex-col gap-2 border-t border-border pt-6 text-xs text-muted sm:flex-row sm:items-center sm:justify-between">
          <p>&copy; {YEAR} Aspis. All rights reserved.</p>
          <p className="font-mono">{VERSION}</p>
        </div>
      </div>
    </footer>
  );
}
