import { existsSync } from "node:fs";
import { join } from "node:path";
import Link from "next/link";
import { Architecture } from "./architecture";
import { HeroTerminal } from "./hero-terminal";
import { HeroVideo } from "./hero-video";
import { highlightShell } from "./highlight";
import { InstallTabs } from "./install-tabs";
import { Reveal } from "./motion";
import ScrollStack, { ScrollStackItem } from "./scroll-stack";
import { ScrollStory } from "./scroll-story";
import { Space } from "./space";
import { UsageTabs } from "./usage-tabs";

const features = [
  {
    href: "/docs/sessions",
    title: "Sessions that survive",
    cmd: "asp new web work",
    body: "Your shell keeps running on the server when Wi-Fi drops or the lid closes. asp reconnects and puts you back.",
  },
  {
    href: "/docs/files",
    title: "File copies that resume",
    cmd: "asp push ./build web:/srv/app",
    body: "scp syntax. A copy cut off halfway picks up where it stopped, not from zero.",
  },
  {
    href: "/docs/port-forwarding",
    title: "Ports, privately",
    cmd: "asp fwd web 5432",
    body: "Reach a remote database or admin page on your laptop. Nothing new opens to the internet.",
  },
  {
    href: "/docs/sharing",
    title: "Share one live session",
    cmd: "asp share web work --read-only",
    body: "A one-time code lets a teammate into that session only, read-only if you like. Kick them out at any time.",
  },
  {
    href: "/docs/members",
    title: "Members and roles",
    cmd: "asp invite web github:alice --for 7d",
    body: "Give people their own login on the server as user or admin, with an expiry if you want one.",
  },
  {
    href: "/docs/sso",
    title: "Sign in with GitHub or Google",
    cmd: "asp login your-server",
    body: "Use your own OAuth app. People get short-lived certificates instead of keys you have to clean up.",
  },
];

// The hero video is a file you drop in public/. Checked when the site is built.
// EXPERIMENT: true = the night sky is fixed behind every section of the home page.
// Set to false to go back to the sky only in the hero (nothing else to change).
const FIXED_BACKGROUND = true;
// Section wrapper: see --bg-scrim in globals.css (the one knob for how much the sky shows).
const PANEL = "fx-section";

const hasVideo = existsSync(join(process.cwd(), "public", "hero.mp4"));
const hasPoster = existsSync(join(process.cwd(), "public", "hero-poster.jpg"));

export default function Home() {
  return (
    <main className="relative flex-1 overflow-x-clip">
      {/* The sky is sticky to <main>, not fixed to the window: it stays pinned
          behind every section, then the end of <main> carries it up and the
          footer pushes it off screen instead of sliding over it. -mb cancels
          its height so the sections start at the top. (overflow-x-clip, not
          hidden, so sticky still works.) */}
      {FIXED_BACKGROUND && (
        <div aria-hidden="true" className="pointer-events-none sticky top-0 -z-10 -mb-[100svh] h-svh">
          <Space fixed />
        </div>
      )}
      <section aria-label="Aspis" className="relative border-b border-border">
        {/* Hero-only sky: pinned while this section scrolls past it. The content
            is pulled up over it with a negative top margin. */}
        {!FIXED_BACKGROUND && (
          <div className="sticky top-0 h-svh">
            <Space />
          </div>
        )}

        <div className={`relative z-10 mx-auto max-w-6xl px-4 sm:px-6 ${FIXED_BACKGROUND ? "" : "-mt-[100svh]"}`}>
          <div className="relative flex min-h-svh flex-col justify-center pb-24 pt-24 sm:pb-28">
            <div className="grid items-center gap-10 text-center lg:grid-cols-[1.1fr_1fr] lg:gap-12 lg:text-left">
              {/* min-w-0: the install pill's one-line command must scroll, not widen the page */}
              <div className="min-w-0">
                <h1 className="font-display text-balance text-[clamp(2.5rem,5.2vw,3.75rem)] font-bold leading-[1.05] tracking-[-0.02em]">
                  <span className="rise block" style={{ animationDelay: "0.1s" }}>
                    Your Wi-Fi dies.
                  </span>
                  <span className="rise block" style={{ animationDelay: "0.28s" }}>
                    Your work doesn&apos;t.
                  </span>
                </h1>
                <p
                  className="rise mt-4 font-display text-xl font-bold tracking-[-0.01em] text-muted sm:text-2xl"
                  style={{ animationDelay: "0.4s" }}
                >
                  Aspis is SSH on{" "}
                  <span className="inline-block -rotate-1 rounded-[0.14em] bg-lime px-[0.12em] pb-[0.04em] text-[#17171a]">
                    steroids.
                  </span>
                </p>
                <p
                  className="rise mx-auto mt-5 max-w-xl text-base leading-relaxed text-muted sm:text-lg lg:mx-0"
                  style={{ animationDelay: "0.5s" }}
                >
                  The SSH you already use, but it survives Wi-Fi drops, resumes cut file copies, shares a live terminal
                  with one code, and controls who is on your server. Same keys. Same config. No cloud.
                </p>
                <div
                  className="rise mt-7 flex flex-wrap items-center justify-center gap-x-6 gap-y-3 lg:justify-start"
                  style={{ animationDelay: "0.6s" }}
                >
                  <Link
                    href="/docs/getting-started/quickstart"
                    className="inline-flex min-h-11 items-center rounded-md bg-lime px-5 text-sm font-medium text-[#17171a] transition-transform duration-150 hover:-translate-y-0.5"
                  >
                    Quickstart
                  </Link>
                  <Link
                    href="/docs"
                    className="inline-flex min-h-11 items-center gap-1 text-sm font-medium text-muted underline-offset-4 transition-colors duration-150 hover:text-text hover:underline"
                  >
                    Read the docs <span aria-hidden="true">→</span>
                  </Link>
                </div>
                <div className="rise mt-4 flex justify-center lg:justify-start" style={{ animationDelay: "0.7s" }}>
                  <InstallTabs compact />
                </div>
              </div>
              <div className="rise min-w-0" style={{ animationDelay: "0.55s" }}>
                <HeroTerminal />
              </div>
            </div>
            <a
              href="#story-title"
              aria-label="Scroll to how a session survives"
              className="scroll-cue absolute bottom-5 left-1/2 flex h-11 w-11 -translate-x-1/2 items-center justify-center rounded-full text-muted transition-colors duration-150 hover:text-text"
            >
              <svg aria-hidden="true" viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="m6 9 6 6 6-6" />
              </svg>
            </a>
          </div>
          {/* Below the first screen: the video rises over the pinned sky to meet the hills.
              Until public/hero.mp4 exists it shows a finished "coming soon" frame. */}
          <div className="mx-auto max-w-4xl pb-20">
            <HeroVideo available={hasVideo} poster={hasPoster ? "/hero-poster.jpg" : undefined} />
          </div>
        </div>
      </section>

      <div className={PANEL}>
        <ScrollStory />
      </div>

      <div className={PANEL}>
      <section aria-labelledby="features-title" className="mx-auto max-w-6xl px-4 pb-24 pt-24 sm:px-6">
        <Reveal>
          <h2 id="features-title" className="fx-copy max-w-2xl text-3xl font-bold leading-tight tracking-tight sm:text-5xl">
            Everything plain SSH makes you script by hand.
          </h2>
        </Reveal>

        {/* The cards pin one under the next as the page scrolls (ScrollStack,
            from React Bits). It uses the page's own scroll, so no parent may
            set overflow: hidden. */}
        <div className="mt-12">
          <ScrollStack
            useWindowScroll
            smoothScroll={false}
            stackPosition={112}
            itemDistance={80}
            itemStackDistance={22}
            itemScale={0.04}
            baseScale={0.86}
            dimAmount={0.16}
            holdDistance={140}
          >
            {features.map((f) => (
              <ScrollStackItem
                key={f.href}
                itemClassName="[--scroll-stack-card-height:25rem] sm:[--scroll-stack-card-height:21rem]"
              >
                <div className="flex h-full min-w-0 flex-col">
                  <h3 className="text-2xl font-bold tracking-tight sm:text-3xl">{f.title}</h3>
                  <p className="mt-3 max-w-xl leading-relaxed text-muted">{f.body}</p>
                  <code className="mt-auto block overflow-x-auto rounded-md border border-border bg-subtle px-4 py-3 font-mono text-sm whitespace-nowrap">
                    <span className="mr-2 text-code-muted">$</span>
                    {highlightShell(f.cmd)}
                  </code>
                  <Link href={f.href} className="mt-4 inline-flex w-fit items-center gap-1 text-sm font-medium text-accent hover:underline">
                    Read the guide <span aria-hidden="true">→</span>
                  </Link>
                </div>
              </ScrollStackItem>
            ))}
          </ScrollStack>
        </div>
      </section>

      </div>

      {/* Solid lime band: the one section that flips the theme. Text on lime is
          always near-black; the terminal stays black. */}
      <section aria-labelledby="real-title" className="on-lime bg-lime text-[#17171a]">
        <div className="mx-auto grid max-w-6xl items-start gap-12 px-4 py-24 sm:px-6 lg:grid-cols-[0.8fr_1.2fr]">
          <Reveal>
            <h2 id="real-title" className="text-3xl font-bold leading-tight tracking-tight sm:text-5xl">
              This is what it actually prints.
            </h2>
            <p className="mt-5 max-w-md leading-relaxed text-[#17171a]/80">
              No mock-ups. These panels are the output of the built <code className="font-mono font-semibold">asp</code> program,
              run on a real machine. Save a server, list it, remove it, and see exactly what a wrong command tells you.
            </p>
            <Link href="/docs/reference/asp" className="mt-6 inline-block text-sm font-semibold underline decoration-2 underline-offset-4 hover:decoration-[3px]">
              See every command →
            </Link>
          </Reveal>
          <Reveal delay={120} className="min-w-0">
            <UsageTabs />
          </Reveal>
        </div>
      </section>

      {/* Solid black: the diagram reads best with no sky or hills behind it. */}
      <div className="relative bg-black">
      <section aria-labelledby="fit-title" className="mx-auto max-w-4xl px-4 py-24 text-center sm:px-6">
        <Reveal>
          <h2 id="fit-title" className="mx-auto text-3xl font-bold leading-tight tracking-tight sm:text-5xl">
            Two programs. Your own connection.
          </h2>
          <p className="mx-auto mt-5 max-w-xl leading-relaxed text-muted">
            <code className="font-mono text-text">asp</code> runs on your laptop and uses the SSH you already have.{" "}
            <code className="font-mono text-text">aspd</code> runs on your server and adds the sessions, sharing and access
            control.
          </p>
        </Reveal>
        <Reveal delay={150} className="mt-10">
          <Architecture />
        </Reveal>
      </section>

      </div>
      <div className={PANEL}>
      <section aria-labelledby="cta-title" className="border-t border-border">
        <div className="mx-auto max-w-3xl px-4 py-24 text-center sm:px-6">
          <Reveal>
            <h2 id="cta-title" className="fx-copy mx-auto text-4xl font-bold leading-tight tracking-tight sm:text-6xl">
              Install it in{" "}
              <span className="inline-block -rotate-1 rounded-[0.14em] bg-lime px-[0.12em] pb-[0.04em] text-[#17171a]">
                one line.
              </span>
            </h2>
            <p className="fx-copy mx-auto mt-5 max-w-lg text-lg text-muted">
              No sudo on your laptop, and the download is checked before it runs. Then add your first server.
            </p>
          </Reveal>
          <Reveal delay={120} className="mx-auto mt-8 max-w-xl text-left">
            <InstallTabs />
          </Reveal>
          <Reveal delay={200} className="mt-8 flex flex-wrap justify-center gap-3">
            <Link
              href="/docs/getting-started/quickstart"
              className="inline-flex min-h-11 items-center rounded-md bg-lime px-5 text-sm font-medium text-[#17171a] transition-transform duration-150 hover:-translate-y-0.5"
            >
              Quickstart
            </Link>
            <Link
              href="/docs/getting-started/server-setup"
              className="inline-flex min-h-11 items-center rounded-md border border-border px-5 text-sm font-medium hover:border-lime"
            >
              Set up a server
            </Link>
          </Reveal>
        </div>
      </section>
      </div>
    </main>
  );
}
