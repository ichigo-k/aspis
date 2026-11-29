// Building blocks for docs pages. A page looks like:
//
//   <DocPage href="/docs/sessions" title="Sessions" lead="...">
//     <h2 id="start">Start a session</h2>
//     <p>...</p>
//     <Code>asp new web work</Code>
//   </DocPage>
//
// Plain h2/h3/p/ul/ol/table/code/a inside DocPage get the docs styles from
// `.doc` in globals.css. Give every h2 and h3 an id: the "On this page"
// outline is built from them.

import Link from "next/link";
import { CopyButton } from "../copy-button";
import { highlightShell } from "../highlight";
import { flat } from "./nav";

export function DocPage({ href, title, lead, children }: { href: string; title: string; lead: React.ReactNode; children: React.ReactNode }) {
  const i = flat.findIndex((p) => p.href === href);
  const page = flat[i];
  const prev = i > 0 ? flat[i - 1] : undefined;
  const next = i >= 0 && i < flat.length - 1 ? flat[i + 1] : undefined;

  return (
    <article>
      <nav aria-label="Breadcrumb" className="mb-4 text-sm text-muted">
        <ol className="flex flex-wrap items-center gap-1.5">
          <li><Link className="hover:text-text" href="/docs">Docs</Link></li>
          {page && page.href !== "/docs" && (
            <>
              <li aria-hidden="true">/</li>
              <li>{page.section}</li>
            </>
          )}
        </ol>
      </nav>
      <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">{title}</h1>
      <p className="mt-3 text-lg leading-relaxed text-muted">{lead}</p>
      <div className="doc mt-8">{children}</div>

      <nav aria-label="Previous and next page" className="mt-16 grid gap-4 border-t border-border pt-8 sm:grid-cols-2">
        {prev ? (
          <Link href={prev.href} className="rounded-lg border border-border p-4 hover:border-accent">
            <span className="text-xs text-muted">Previous</span>
            <span className="mt-1 block font-medium">← {prev.title}</span>
          </Link>
        ) : (
          <span />
        )}
        {next && (
          <Link href={next.href} className="rounded-lg border border-border p-4 text-right hover:border-accent">
            <span className="text-xs text-muted">Next</span>
            <span className="mt-1 block font-medium">{next.title} →</span>
          </Link>
        )}
      </nav>
    </article>
  );
}

// A code block. `children` is the text, one command per line.
// lang "sh" (default) and "powershell" show a prompt on each line;
// "text" is output or a file, with no prompt. Copy copies the text without prompts.
export function Code({ children, lang = "sh", title }: { children: string; lang?: "sh" | "powershell" | "text"; title?: string }) {
  const text = children.replace(/^\n+|\s+$/g, "");
  const prompt = lang === "sh" ? "$" : lang === "powershell" ? "PS>" : "";
  const label = title ?? (lang === "powershell" ? "PowerShell" : lang === "text" ? "Output" : "Shell");
  return (
    <div className="overflow-hidden rounded-lg border border-border bg-code-bg text-code-text">
      <div className="flex items-center justify-between gap-3 border-b border-white/10 py-1.5 pl-4 pr-1.5">
        <span className="font-mono text-xs text-code-muted">{label}</span>
        <CopyButton text={text} label={`Copy ${label.toLowerCase()}`} />
      </div>
      <pre className="overflow-x-auto px-4 py-3 font-mono text-[13px] leading-6">
        <code>
          {text.split("\n").map((line, i) => (
            <span key={i} className="block">
              {prompt && line.trim() && !line.startsWith("#") && (
                <span className="mr-2 select-none text-code-muted">{prompt}</span>
              )}
              <span className={line.startsWith("#") ? "text-code-muted" : undefined}>
                {line.startsWith("#") || lang === "text" ? line || " " : highlightShell(line)}
              </span>
            </span>
          ))}
        </code>
      </pre>
    </div>
  );
}

const calloutTone = {
  note: { box: "border-note/40 bg-note-bg", title: "text-note", label: "Note" },
  tip: { box: "border-ok/40 bg-ok-bg", title: "text-ok", label: "Tip" },
  warning: { box: "border-warn/40 bg-warn-bg", title: "text-warn", label: "Warning" },
  danger: { box: "border-danger/40 bg-danger-bg", title: "text-danger", label: "Careful" },
};

// A boxed note. type: note (default), tip, warning, danger.
export function Callout({ type = "note", title, children }: { type?: keyof typeof calloutTone; title?: string; children: React.ReactNode }) {
  const t = calloutTone[type];
  return (
    <div role="note" className={`rounded-lg border px-4 py-3 ${t.box}`}>
      <p className={`text-sm font-semibold ${t.title}`}>{title ?? t.label}</p>
      <div className="mt-1 text-[15px] leading-relaxed [&>*+*]:mt-2">{children}</div>
    </div>
  );
}

// "Before you start" box at the top of a how-to page.
export function Prereqs({ children }: { children: React.ReactNode }) {
  return (
    <div className="rounded-lg border border-border bg-subtle px-5 py-4">
      <p className="text-sm font-semibold">Before you start</p>
      <ul className="mt-2 list-disc space-y-1 pl-5 text-[15px]">{children}</ul>
    </div>
  );
}

// Numbered steps with a line down the left. Each Step has a title and body.
export function Steps({ children }: { children: React.ReactNode }) {
  return <ol className="!list-none !pl-0 [counter-reset:step]">{children}</ol>;
}

export function Step({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <li className="relative border-l border-border pb-8 pl-8 last:border-transparent last:pb-0 [counter-increment:step] before:absolute before:-left-3.5 before:top-0 before:flex before:h-7 before:w-7 before:items-center before:justify-center before:rounded-full before:border before:border-border before:bg-bg before:text-xs before:font-semibold before:content-[counter(step)]">
      <p className="font-semibold leading-7">{title}</p>
      <div className="mt-2 [&>*+*]:mt-3">{children}</div>
    </li>
  );
}

// A table of flags or arguments: rows of [name, description].
export function Options({ rows, head = ["Option", "What it does"] }: { rows: [string, React.ReactNode][]; head?: [string, string] }) {
  return (
    <div className="overflow-x-auto">
      <table>
        <thead>
          <tr>
            <th scope="col">{head[0]}</th>
            <th scope="col">{head[1]}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, desc]) => (
            <tr key={name}>
              <td className="whitespace-nowrap"><code>{name}</code></td>
              <td>{desc}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// Grid of links to other pages, for overview pages.
export function Cards({ items }: { items: { title: string; href: string; body: string }[] }) {
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      {items.map((c) => (
        <Link key={c.href} href={c.href} className="block rounded-lg border border-border p-4 !no-underline hover:border-accent">
          <span className="font-semibold text-text">{c.title} →</span>
          <span className="mt-1 block text-sm leading-relaxed text-muted">{c.body}</span>
        </Link>
      ))}
    </div>
  );
}

// Marks a feature or command that is planned but not working yet.
export function Planned({ children = "Planned" }: { children?: React.ReactNode }) {
  return (
    <span className="ml-2 inline-block rounded-full border border-warn/40 bg-warn-bg px-2 py-0.5 align-middle text-xs font-medium text-warn">
      {children}
    </span>
  );
}
