import type { Metadata } from "next";
import { Callout, Cards, Code, DocPage } from "./parts";

export const metadata: Metadata = {
  title: "Overview",
  description: "What Aspis is, its two programs, and where to start.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs"
      title="Aspis documentation"
      lead="Aspis adds the things plain SSH makes you script by hand: sessions that survive a dropped connection, resumable file copies, a one-time code to share a live terminal, and access control for the people on your server."
    >
      <h2 id="how-it-fits">How it fits together</h2>
      <p>Aspis is two programs:</p>
      <ul>
        <li>
          <strong><code>asp</code></strong>, the client. It goes on your laptop (Linux, macOS or Windows). It uses the{" "}
          <code>ssh</code> already on your machine, so your keys, <code>~/.ssh/config</code>, agents and jump hosts keep working.
        </li>
        <li>
          <strong><code>aspd</code></strong>, the server helper. It goes on each Linux server and keeps your sessions running,
          hands out short-lived certificates, and keeps a log of who did what.
        </li>
      </ul>
      <p>
        There is no Aspis cloud and no central server. Everything happens over SSH between your laptop and your own servers.
        Your server&apos;s <code>sshd</code> still does all the logging in. <code>aspd</code> never sees passwords or private keys.
      </p>

      <h2 id="try-it">Try it in a minute</h2>
      <p>Install the client, save a server, and start a session that survives a dropped connection:</p>
      <Code>{`curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh
asp add web you@your-server
asp new web work`}</Code>
      <Callout type="note">
        <p>
          Sessions work best with <code>aspd</code> on the server; without it, asp falls back to <code>tmux</code>. Sharing,
          members and the dashboard need <code>aspd</code>. See <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </p>
      </Callout>

      <h2 id="start-here">Start here</h2>
      <Cards
        items={[
          { title: "Install", href: "/docs/getting-started/install", body: "Get asp on your laptop and aspd on your server." },
          { title: "Set up a server", href: "/docs/getting-started/server-setup", body: "Five steps on a fresh Linux server." },
          { title: "Quickstart", href: "/docs/getting-started/quickstart", body: "Your first session, file copy and shared terminal." },
          { title: "asp commands", href: "/docs/reference/asp", body: "Every command and flag in one place." },
        ]}
      />

      <h2 id="guides">Guides</h2>
      <Cards
        items={[
          { title: "Sessions", href: "/docs/sessions", body: "Keep a shell running through Wi-Fi drops and a closed lid." },
          { title: "File transfer", href: "/docs/files", body: "Copy with scp syntax. A cut copy resumes where it stopped." },
          { title: "Port forwarding", href: "/docs/port-forwarding", body: "Reach a remote database or admin page from your laptop." },
          { title: "Share a session", href: "/docs/sharing", body: "Let a teammate into one live session with a one-time code." },
          { title: "Members and roles", href: "/docs/members", body: "Give people their own login on the server, with expiry." },
          { title: "Sign in with GitHub or Google", href: "/docs/sso", body: "Short-lived certificates from your own OAuth app." },
        ]}
      />
    </DocPage>
  );
}
