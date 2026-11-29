import type { Metadata } from "next";
import { Callout, Code, DocPage, Prereqs, Step, Steps } from "../../parts";

export const metadata: Metadata = {
  title: "Quickstart",
  description: "Save a server, start a session, drop the connection and come back, copy a file, and share a session.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/getting-started/quickstart"
      title="Quickstart"
      lead="Your first run, end to end: save a server, start a session, lose the connection and get it back, copy a file, and let a teammate into your session."
    >
      <Prereqs>
        <li>
          <code>asp</code> on your laptop. See <a href="/docs/getting-started/install">Install</a>.
        </li>
        <li>
          A Linux server with <code>aspd</code> set up. See <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </li>
        <li>An SSH login to that server that already works with plain <code>ssh</code>.</li>
      </Prereqs>
      <p>
        This guide calls the server <code>web</code> and the session <code>work</code>. Use your own names.
      </p>

      <h2 id="add-a-server">Save the server</h2>
      <Code>{`asp add web you@your-server`}</Code>
      <Code lang="text">{`saved web (you@your-server). Connect with: asp web`}</Code>
      <p>
        <code>asp</code> writes the server into <code>~/.ssh/aspis_config</code> and includes that file from your{" "}
        <code>~/.ssh/config</code>, so <code>ssh web</code> works too. If SSH listens on another port, add <code>-p 2222</code>.
      </p>
      <p>Connect once to check the login:</p>
      <Code>{`asp web`}</Code>
      <p>
        This is a plain <code>ssh</code> login. Type <code>exit</code> to leave. More in <a href="/docs/servers">Saved servers</a>.
      </p>

      <h2 id="start-a-session">Start a session</h2>
      <Code>{`asp new web work`}</Code>
      <p>
        You get a shell on the server. The shell runs inside a session that <code>aspd</code> keeps on the server, so it keeps
        running when your connection goes away.
      </p>

      <h2 id="detach">Detach and come back</h2>
      <p>
        Press <kbd>Ctrl-b</kbd>, then <kbd>d</kbd>. You are back on your laptop, and the session is still running on the server.
        List your sessions:
      </p>
      <Code>{`asp sessions web`}</Code>
      <p>Attach again:</p>
      <Code>{`asp attach web work`}</Code>

      <h2 id="drop-the-connection">Drop the connection</h2>
      <p>
        Start something long in the session, like <code>top</code>. Then turn off Wi-Fi, or close the lid for a minute. When{" "}
        <code>ssh</code> loses the connection, <code>asp</code> waits and tries again:
      </p>
      <Code lang="text">{`asp: connection lost, retrying in 1s (try 1/30)`}</Code>
      <p>
        The wait doubles each time, up to 15 seconds. When the network is back, <code>asp</code> reattaches and you see{" "}
        <code>top</code> still running. After 30 failed tries in a row it gives up. The session is still on the server, so run{" "}
        <code>asp attach web work</code> later.
      </p>
      <p>
        To end the session, type <code>exit</code> inside it, or run <code>asp kill web work</code>. More in{" "}
        <a href="/docs/sessions">Sessions</a>.
      </p>

      <h2 id="copy-a-file">Copy a file</h2>
      <p>Upload a file to your home folder on the server:</p>
      <Code>{`asp push notes.txt web:notes.txt`}</Code>
      <p>Download it again:</p>
      <Code>{`asp pull web:notes.txt notes-copy.txt`}</Code>
      <p>
        With <code>aspd</code> on the server, a copy that is cut off resumes where it stopped. Without it, <code>asp</code> falls
        back to <code>scp</code> and says so. <code>asp cp</code> takes the same arguments as <code>scp</code>. More in{" "}
        <a href="/docs/files">File transfer</a>.
      </p>

      <h2 id="share-a-session">Share the session</h2>
      <p>Make a one-time invite code for the <code>work</code> session:</p>
      <Code>{`asp share web work`}</Code>
      <p><code>asp</code> prints the code, when it expires, and the command your teammate runs:</p>
      <Code lang="text">{`Invite code: <code>
Guest can type. Works once. Expires <date and time>.
Guest runs: asp join <server-address> work --code <code>`}</Code>
      <p>
        Send the <code>asp join</code> line to your teammate, with <code>&lt;server-address&gt;</code> filled in. They need{" "}
        <code>asp</code> installed, and they must be able to reach the server&apos;s SSH port and the enrollment port (7443 by
        default). Add <code>--read-only</code> to <code>asp share</code> if they should only watch.
      </p>
      <p>
        See who is in the session. <code>asp kick web work &lt;guest&gt;</code> removes one guest, and{" "}
        <code>asp unshare</code> stops sharing and removes every guest:
      </p>
      <Code>{`asp who web work
asp unshare web work`}</Code>
      <Callout type="note">
        <p>
          Sharing needs the <code>aspd</code> service running and sshd set up to trust its certificates (steps 3 and 4 of{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>). More in <a href="/docs/sharing">Share a session</a>.
        </p>
      </Callout>

      <h2 id="summary">What you did</h2>
      <Steps>
        <Step title="Saved a server">
          <p><code>asp add web you@your-server</code></p>
        </Step>
        <Step title="Started a session that survives a dropped connection">
          <p><code>asp new web work</code>, then <kbd>Ctrl-b</kbd> <kbd>d</kbd> and <code>asp attach web work</code></p>
        </Step>
        <Step title="Copied a file both ways">
          <p><code>asp push</code> and <code>asp pull</code></p>
        </Step>
        <Step title="Shared the session once">
          <p><code>asp share web work</code></p>
        </Step>
      </Steps>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li><a href="/docs/sessions">Sessions</a>: list, attach and end sessions.</li>
        <li><a href="/docs/port-forwarding">Port forwarding</a>: reach a remote database from your laptop.</li>
        <li><a href="/docs/keys">Keys and passkeys</a>: make a new SSH key or a hardware-backed one.</li>
        <li><a href="/docs/members">Members and roles</a>: give people their own login.</li>
      </ul>
    </DocPage>
  );
}
