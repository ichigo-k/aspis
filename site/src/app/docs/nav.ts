// The docs sidebar, in reading order. Prev/next links and breadcrumbs come
// from this list too, so a new page only needs an entry here.
export type NavItem = { title: string; href: string };
export type NavSection = { title: string; items: NavItem[] };

export const nav: NavSection[] = [
  {
    title: "Getting started",
    items: [
      { title: "Overview", href: "/docs" },
      { title: "Install", href: "/docs/getting-started/install" },
      { title: "Set up a server", href: "/docs/getting-started/server-setup" },
      { title: "Quickstart", href: "/docs/getting-started/quickstart" },
    ],
  },
  {
    title: "Using asp",
    items: [
      { title: "Saved servers", href: "/docs/servers" },
      { title: "Sessions", href: "/docs/sessions" },
      { title: "File transfer", href: "/docs/files" },
      { title: "Port forwarding", href: "/docs/port-forwarding" },
      { title: "Keys and passkeys", href: "/docs/keys" },
      { title: "Share a session", href: "/docs/sharing" },
    ],
  },
  {
    title: "Server access",
    items: [
      { title: "Members and roles", href: "/docs/members" },
      { title: "Sign in with GitHub or Google", href: "/docs/sso" },
      { title: "Dashboard", href: "/docs/dashboard" },
      { title: "Shield", href: "/docs/shield" },
    ],
  },
  {
    title: "Reference",
    items: [
      { title: "asp commands", href: "/docs/reference/asp" },
      { title: "aspd commands", href: "/docs/reference/aspd" },
      { title: "How it works", href: "/docs/reference/how-it-works" },
      { title: "Troubleshooting", href: "/docs/reference/troubleshooting" },
    ],
  },
];

export const flat = nav.flatMap((s) => s.items.map((i) => ({ ...i, section: s.title })));
