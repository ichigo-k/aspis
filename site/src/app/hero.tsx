import { InstallTabs } from "./install-tabs";

const RELEASES = "https://github.com/ichigo-k/aspis-releases/releases/latest";

// Isometric stack of three panels: the three things asp adds to SSH.
function Stack() {
  const panel =
    "absolute left-1/2 top-1/2 w-[340px] -translate-x-1/2 -translate-y-1/2 rounded-2xl border bg-surface/95 p-6 font-mono text-[13px] leading-6 shadow-[0_40px_60px_-30px_rgb(0_0_0/0.9)]";
  return (
    <div aria-hidden="true" className="relative mx-auto hidden h-[520px] lg:block w-full max-w-[520px] [perspective:1400px]">
      <div className="absolute inset-0 [transform:rotateX(48deg)_rotateZ(-32deg)] [transform-style:preserve-3d]">
        <div className={`${panel} border-line [transform:translateZ(-110px)_translateY(90px)]`}>
          <p className="text-muted">shield</p>
          <p className="mt-2">blocked 203.0.113.7 <span className="text-bad">×</span></p>
          <p>blocked 198.51.100.4 <span className="text-bad">×</span></p>
          <p className="text-muted">3 today</p>
        </div>
        <div className={`${panel} border-line [transform:translateZ(0px)]`}>
          <p className="text-muted">share · work</p>
          <p className="mt-2">code <span className="text-text">4F7K-29QD</span></p>
          <p>bob joined, read-only</p>
          <p className="text-muted">bob ran: git status</p>
        </div>
        <div className={`${panel} border-accent/60 [transform:translateZ(110px)_translateY(-90px)]`}>
          <p className="text-muted">session · deploy</p>
          <p className="mt-2"><span className="text-accent">kephas@web</span>:~$ ./migrate.sh</p>
          <p>rows 1,204 · 100%</p>
          <p className="flex items-center gap-2 text-accent">
            <span className="glow inline-block h-2 w-2 rounded-full bg-accent" /> reconnected
          </p>
        </div>
      </div>
      {/* thin guide lines, like a technical drawing */}
      <svg className="absolute inset-0 h-full w-full text-line" viewBox="0 0 480 440" fill="none">
        <path d="M40 360 L150 300 M330 120 L440 60 M60 120 L120 150 M360 330 L430 370" stroke="currentColor" />
      </svg>
    </div>
  );
}

export function Hero() {
  return (
    <section className="relative pb-20 pt-14 md:pb-28 md:pt-20">
      <div aria-hidden="true" className="hero-grid pointer-events-none absolute inset-x-[-50vw] top-0 h-[620px]" />
      <div className="relative grid items-center gap-12 lg:grid-cols-[1.1fr_1fr]">
        <div className="min-w-0">
          <a
            href={RELEASES}
            className="inline-flex min-h-9 items-center gap-2 rounded-full border border-line bg-surface px-3 font-mono text-xs text-muted hover:border-accent hover:text-text"
          >
            <span className="glow h-1.5 w-1.5 rounded-full bg-accent" aria-hidden="true" />
            v0.1.0 is out <span aria-hidden="true">→</span>
          </a>

          <h1 className="mt-7 text-[clamp(2.75rem,6.5vw,5.25rem)] font-medium leading-[0.95] tracking-[-0.03em]">
            <span className="fade-1 block">SSH that</span>
            <span className="fade-2 block">never lets</span>
            <span className="block">
              you{" "}
              <span className="relative inline-block">
                drop.
                <svg
                  aria-hidden="true"
                  className="absolute -bottom-5 left-0 w-full text-accent"
                  viewBox="0 0 200 16"
                  preserveAspectRatio="none"
                  fill="none"
                >
                  <path d="M3 11 C 50 3, 110 3, 197 8" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
                  <path d="M30 14 C 80 9, 130 9, 170 12" stroke="currentColor" strokeWidth="2" strokeLinecap="round" opacity="0.6" />
                </svg>
              </span>
            </span>
          </h1>

          <p className="mt-8 max-w-[44ch] text-lg leading-relaxed text-muted">
            Your shell keeps running when Wi-Fi dies. Share a live terminal with one code. Shield the server from bad
            logins. No cloud, just your servers.
          </p>

          <div className="mt-8 max-w-xl">
            <InstallTabs />
          </div>

          <div className="mt-10 grid max-w-xl grid-cols-3 divide-x divide-line border-b border-line pb-6">
            {[
              ["2", "binaries"],
              ["6", "builds"],
              ["0", "cloud services"],
            ].map(([n, label]) => (
              <div key={label} className="px-5 first:pl-0">
                <p className="text-4xl font-medium tracking-tight">{n}</p>
                <p className="mt-1 text-sm text-muted">{label}</p>
              </div>
            ))}
          </div>
          <p className="mt-4 text-sm text-muted">Linux, macOS and Windows, on amd64 and arm64.</p>
        </div>

        <Stack />
      </div>
    </section>
  );
}
