import { CommandLine } from "./copy-button";
import { Hero } from "./hero";

const RELEASES = "https://github.com/ichigo-k/aspis-releases/releases/latest";
const BASE = `${RELEASES}/download`;

const features = [
  {
    cmd: "asp new web work",
    title: "Sessions that survive",
    body: "Your shell keeps running when Wi-Fi drops or the lid closes. asp reconnects and puts you back where you were.",
  },
  {
    cmd: "asp share web work --read-only",
    title: "Share a terminal",
    body: "Make a one-time code. A teammate joins your live session, read-only if you like. Commands they type are logged.",
  },
  {
    cmd: "asp push ./build web:/srv/app",
    title: "Files that resume",
    body: "Upload and download with scp syntax. A cut connection picks up where it stopped, not from zero.",
  },
  {
    cmd: "asp fwd web 5432",
    title: "Ports, privately",
    body: "Open a database or admin page on your laptop through SSH. Nothing new on the public internet.",
  },
  {
    cmd: "asp login web --provider github",
    title: "Sign in with GitHub or Google",
    body: "Let people in by GitHub or Google account. Short-lived certificates, revoked the moment you say so.",
  },
  {
    cmd: "asp audit web",
    title: "A shield for the server",
    body: "Block bad addresses, see who knocked, and check the server's SSH settings.",
  },
];

const methods = [
  { what: "Script", client: `curl -fsSL ${BASE}/install.sh | sh`, server: `curl -fsSL ${BASE}/install.sh | sh -s -- --server` },
  { what: "Homebrew", client: "brew install ichigo-k/tap/asp", server: "brew install ichigo-k/tap/aspd" },
  { what: "Scoop", client: "scoop bucket add ichigo-k https://github.com/ichigo-k/scoop-bucket; scoop install asp", server: "scoop install aspd" },
];

const serverSteps = [
  { note: "Install the server helper.", cmd: `curl -fsSL ${BASE}/install.sh | sh -s -- --server` },
  { note: "Put it where root can find it.", cmd: "sudo install -m 0755 ~/.local/bin/aspd /usr/local/bin/aspd" },
  { note: "Start it in the background.", cmd: "sudo systemd-run --unit=aspd /usr/local/bin/aspd serve" },
  { note: "Let SSH trust aspd. Keep your login open while you test.", cmd: "sudo aspd setup-sshd --apply && sudo systemctl reload ssh" },
  { note: "From your laptop, save the server and go.", cmd: "asp add web you@your-server && asp web" },
];

function Section({ id, kicker, title, children }: { id: string; kicker: string; title: string; children: React.ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="border-t border-line py-20">
      <p className="font-mono text-xs uppercase tracking-widest text-accent">{kicker}</p>
      <h2 id={`${id}-title`} className="mt-3 text-2xl font-semibold tracking-tight sm:text-3xl">
        {title}
      </h2>
      <div className="mt-10">{children}</div>
    </section>
  );
}

// An example session (written, not recorded): a long job keeps running
// through a dropped connection.
function Terminal() {
  const p = <span className="select-none text-muted">$ </span>;
  const r = <span className="select-none text-ok">kephas@web</span>;
  return (
    <figure className="overflow-hidden rounded-xl border border-line bg-surface shadow-[0_30px_80px_-40px_rgb(0_0_0/0.9)]">
      <div className="flex items-center justify-between border-b border-line px-4 py-3">
        <div className="flex gap-2" aria-hidden="true">
          <span className="h-3 w-3 rounded-full bg-line" />
          <span className="h-3 w-3 rounded-full bg-line" />
          <span className="h-3 w-3 rounded-full bg-line" />
        </div>
        <figcaption className="font-mono text-xs text-muted">asp new web deploy</figcaption>
        <span className="font-mono text-xs text-muted">example</span>
      </div>
      <div className="grid md:grid-cols-[1fr_15rem]">
        <pre className="overflow-x-auto p-6 font-mono text-[13px] leading-7">
          <code>
            {p}asp add web kephas@143.110.143.135{"\n"}
            <span className="text-muted">saved web</span>
            {"\n"}
            {p}asp new web deploy{"\n"}
            <span className="text-muted">[session deploy: type `aspd detach` to leave it running]</span>
            {"\n"}
            {r}:~$ ./migrate.sh{"\n"}
            migrating 1,204 rows … 64%{"\n"}
            <span className="text-bad">asp: connection lost, retrying in 1s (try 1/20)</span>
            {"\n"}
            migrating 1,204 rows … 100%{"\n"}
            {r}:~$ <span className="cursor" aria-hidden="true" />
          </code>
        </pre>
        <aside className="hidden border-l border-line p-6 md:block">
          <p className="font-mono text-xs uppercase tracking-widest text-muted">What happened</p>
          <ol className="mt-4 space-y-4 text-sm">
            <li className="flex gap-3"><span className="font-mono text-accent">1</span>Wi-Fi dropped mid-job.</li>
            <li className="flex gap-3"><span className="font-mono text-accent">2</span>The shell kept running on the server.</li>
            <li className="flex gap-3"><span className="font-mono text-accent">3</span>asp reconnected on its own.</li>
          </ol>
        </aside>
      </div>
    </figure>
  );
}

export default function Home() {
  return (
    <>
      <header className="sticky top-0 z-10 border-b border-line bg-bg/90 backdrop-blur-sm">
        <nav aria-label="Main" className="mx-auto flex h-14 max-w-6xl items-center justify-between px-6">
          <a href="#top" className="font-mono text-sm font-medium">
            <span className="mr-1.5 inline-block h-3 w-1.5 bg-accent align-[-1px]" aria-hidden="true" />aspis
          </a>
          <ul className="flex items-center gap-1 text-sm text-muted">
            <li className="hidden sm:block"><a className="rounded px-3 py-2 hover:text-text" href="#features">Features</a></li>
            <li className="hidden sm:block"><a className="rounded px-3 py-2 hover:text-text" href="#install">Install</a></li>
            <li className="hidden sm:block"><a className="rounded px-3 py-2 hover:text-text" href="#server">Server</a></li>
            <li>
              <a className="rounded-md border border-line px-3 py-2 text-text hover:border-accent" href={RELEASES}>
                Download
              </a>
            </li>
          </ul>
        </nav>
      </header>

      <main id="top" className="mx-auto w-full max-w-6xl overflow-x-clip px-6">
        <Hero />

        <div className="pb-20">
          <Terminal />
        </div>

        <Section id="features" kicker="What it does" title="Everything plain SSH makes you script by hand.">
          <dl className="divide-y divide-line border-y border-line">
            {features.map((f) => (
              <div key={f.title} className="grid gap-2 py-6 md:grid-cols-[18rem_1fr] md:gap-10">
                <dt>
                  <p className="font-medium">{f.title}</p>
                  <code className="mt-1 block font-mono text-xs text-accent">{f.cmd}</code>
                </dt>
                <dd className="max-w-[60ch] leading-relaxed text-muted">{f.body}</dd>
              </div>
            ))}
          </dl>
        </Section>

        <Section id="install" kicker="Install" title="Two tools. Install one or both.">
          <div className="mb-8 grid gap-4 sm:grid-cols-2">
            <div className="rounded-lg border border-line p-5">
              <p className="font-mono text-sm text-accent">asp</p>
              <p className="mt-2 text-muted">The client. Goes on your laptop.</p>
            </div>
            <div className="rounded-lg border border-line p-5">
              <p className="font-mono text-sm text-accent">aspd</p>
              <p className="mt-2 text-muted">The server helper. Goes on each server.</p>
            </div>
          </div>
          <div className="overflow-x-auto rounded-lg border border-line">
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead className="bg-surface text-muted">
                <tr>
                  <th scope="col" className="px-4 py-3 font-medium">How</th>
                  <th scope="col" className="px-4 py-3 font-medium">asp (laptop)</th>
                  <th scope="col" className="px-4 py-3 font-medium">aspd (server)</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {methods.map((m) => (
                  <tr key={m.what}>
                    <th scope="row" className="px-4 py-3 align-top font-medium">{m.what}</th>
                    <td className="px-4 py-3 align-top"><code className="font-mono text-xs break-all">{m.client}</code></td>
                    <td className="px-4 py-3 align-top"><code className="font-mono text-xs break-all">{m.server}</code></td>
                  </tr>
                ))}
                <tr>
                  <th scope="row" className="px-4 py-3 font-medium">By hand</th>
                  <td colSpan={2} className="px-4 py-3 text-muted">
                    Download the archive for your system from{" "}
                    <a className="text-accent underline underline-offset-4" href={RELEASES}>GitHub Releases</a>, check it
                    against <code className="font-mono text-xs">checksums.txt</code>, and put the binary on your PATH.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p className="mt-4 text-sm text-muted">
            Already installed? <code className="font-mono text-text">asp update</code> tells you the upgrade command for how
            you installed it.
          </p>
        </Section>

        <Section id="server" kicker="Server setup" title="Five steps on a fresh Linux server.">
          <ol className="space-y-6">
            {serverSteps.map((s, i) => (
              <li key={s.cmd} className="grid gap-3 md:grid-cols-[2.5rem_1fr]">
                <span aria-hidden="true" className="font-mono text-sm text-accent">
                  {String(i + 1).padStart(2, "0")}
                </span>
                <div>
                  <p className="mb-2">{s.note}</p>
                  <CommandLine cmd={s.cmd} />
                </div>
              </li>
            ))}
          </ol>
          <p className="mt-8 max-w-[60ch] text-sm text-muted">
            Step 4 changes how the server accepts SSH logins. Undo it with{" "}
            <code className="font-mono text-text">sudo rm /etc/ssh/sshd_config.d/50-aspd.conf && sudo systemctl reload ssh</code>.
          </p>
        </Section>
      </main>

      <footer className="border-t border-line">
        <div className="mx-auto flex max-w-6xl flex-col gap-2 px-6 py-8 text-sm text-muted sm:flex-row sm:justify-between">
          <p className="font-mono">aspis · no cloud, no central server</p>
          <a className="hover:text-text" href={RELEASES}>Releases and checksums</a>
        </div>
      </footer>
    </>
  );
}
