import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Sessions",
  description: "Start a shell on a server that keeps running when your connection drops, and reattach to it later.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/sessions"
      title="Sessions"
      lead="A session is a shell on your server that keeps running when you close your laptop or lose Wi-Fi. asp reconnects to it on its own, and you can come back to it later from any terminal."
    >
      <Prereqs>
        <li>
          <code>asp</code> on your laptop and a saved server. See <a href="/docs/servers">Saved servers</a>.
        </li>
        <li>
          <code>aspd</code> on the server, or <code>tmux</code> if you do not want to install <code>aspd</code>. See{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </li>
      </Prereqs>

      <h2 id="commands">The commands</h2>
      <Options
        head={["Command", "What it does"]}
        rows={[
          ["asp new <server> <session>", "Start a session and attach to it."],
          ["asp attach <server> <session>", "Attach to a session that is already running."],
          ["asp sessions <server>", "List your sessions on the server."],
          ["asp detach", "Print how to detach. The keys are Ctrl-b then d."],
          ["asp kill <server> <session>", "End a session and the shell inside it."],
        ]}
      />

      <h2 id="start-a-session">Start a session</h2>
      <Steps>
        <Step title="Create the session">
          <p>
            Pick a name for the session. Here the server is <code>web</code> and the session is <code>work</code>:
          </p>
          <Code>asp new web work</Code>
          <p>You get a shell on the server. Work in it as you would in a normal SSH login.</p>
        </Step>
        <Step title="Leave it running">
          <p>
            Press <strong>Ctrl-b</strong>, let go, then press <strong>d</strong>. You are back on your laptop and the
            shell keeps running on the server:
          </p>
          <Code lang="text">[detached from work]</Code>
        </Step>
        <Step title="Come back to it">
          <Code>asp attach web work</Code>
          <p>
            You see the recent output of the session again and can carry on where you were.
          </p>
        </Step>
      </Steps>

      <h3 id="session-names">Session names</h3>
      <p>
        A name starts with a letter or a digit, and then uses only letters, digits, <code>.</code>, <code>_</code> and{" "}
        <code>-</code>. It can be up to 64 characters long. The name goes into a command that runs on the server, so asp
        checks it before it connects:
      </p>
      <Code lang="text">asp: bad session name &quot;my work&quot; (use letters, digits, . _ -)</Code>
      <p>
        Names are per user. Two people on the same server can both have a session called <code>work</code>.
      </p>

      <h2 id="reconnect">What happens when the connection drops</h2>
      <p>
        asp runs <code>ssh</code> with keep-alive checks: ssh asks the server for a reply every 15 seconds and gives up
        after 3 missed replies. When ssh gives up, asp does not exit. It waits, connects again and reattaches to the same
        session:
      </p>
      <Code lang="text">{`asp: connection lost, retrying in 1s (try 1/30)
asp: connection lost, retrying in 2s (try 2/30)
asp: connection lost, retrying in 4s (try 3/30)`}</Code>
      <p>
        The wait doubles after each try (1, 2, 4, 8 seconds) and stops growing at 15 seconds. After 30 tries asp gives up:
      </p>
      <Code lang="text">asp: connection lost; gave up after 30 tries</Code>
      <p>
        Your session is still running on the server. Run <code>asp attach web work</code> when your network is back.
      </p>
      <Callout type="note">
        <p>
          asp only retries when ssh reports a lost connection (ssh&apos;s exit code 255). If you detach or the shell exits, asp
          stops at once. ssh also uses 255 for some other failures, such as a refused login, so if the retries start right
          away, read the ssh message above them and press Ctrl-C.
        </p>
      </Callout>

      <h2 id="on-the-server">What keeps the shell alive on the server</h2>
      <p>
        <code>asp new</code> and <code>asp attach</code> check whether the server has <code>aspd</code>. If it does, they
        use the session keeper built into <code>aspd</code>. If it does not, they use <code>tmux</code>.
      </p>

      <h3 id="aspd-keeper">With aspd</h3>
      <p>
        <code>aspd session new work</code> starts a small background process, owned by you, that holds your shell
        (<code>$SHELL</code>, or <code>/bin/sh</code> if it is not set) on its own terminal. That process is detached from
        your SSH login, so it keeps running after ssh exits. Your SSH login only connects your keyboard and screen to it.
      </p>
      <ul>
        <li>
          Each session has a socket at <code>/tmp/aspd-&lt;uid&gt;/&lt;name&gt;.sock</code> and a log at{" "}
          <code>/tmp/aspd-&lt;uid&gt;/&lt;name&gt;.log</code>. The folder must belong to you and be closed to other users,
          or <code>aspd</code> will not use it.
        </li>
        <li>
          Everything runs as your own user over SSH, so you can only reach your own sessions. The <code>aspd</code> service
          does not need to be running for sessions to work.
        </li>
        <li>
          The keeper remembers the last 64 KB of output. When you attach, you see it again.
        </li>
        <li>
          You can attach to the same session from two terminals at once. Both see the same screen.
        </li>
      </ul>
      <p>Other messages you may see when you leave a session:</p>
      <Code lang="text">{`[session work ended (exit 0)]
[connection to work closed; the session keeps running]`}</Code>
      <p>
        The first means the shell itself exited (you typed <code>exit</code>), so the session is gone. The second means
        the connection closed while the session was still running.
      </p>

      <h3 id="tmux-fallback">With tmux</h3>
      <p>
        Without <code>aspd</code>, asp runs <code>tmux new-session</code> and <code>tmux attach-session</code> for you.
        Its sessions are named <code>asp-&lt;name&gt;</code>, so asp never touches tmux sessions you made yourself.
        Reconnecting works the same way. Ctrl-b then d is also tmux&apos;s own detach key.
      </p>
      <Callout type="note">
        <p>
          Sharing a session and the dashboard&apos;s session list work only with sessions kept by <code>aspd</code>.
        </p>
      </Callout>

      <h3 id="reboot">When a session ends</h3>
      <p>
        A session ends when its shell exits, when you run <code>asp kill</code>, or when the server restarts. A restart
        stops every process, so sessions do not survive it.
      </p>

      <h2 id="detach">Detach</h2>
      <p>
        You detach from inside the session, with the keys <strong>Ctrl-b</strong> then <strong>d</strong>. The{" "}
        <code>asp detach</code> command does not detach anything by itself. It prints a reminder:
      </p>
      <Code lang="text">To detach, press Ctrl-b then d. The session keeps running on the server.</Code>
      <p>
        With the <code>aspd</code> keeper, Ctrl-b followed by any other key is passed to your shell unchanged. To send a
        single Ctrl-b to a program in the session (for example a <code>tmux</code> you run inside it), press Ctrl-b twice.
      </p>

      <h2 id="list-sessions">List your sessions</h2>
      <Code>asp sessions web</Code>
      <p>
        With <code>aspd</code>, each line shows the session name, when it was created (in the server&apos;s local time) and
        how many terminals are attached to it right now. The oldest session comes first:
      </p>
      <Code lang="text">{`work    created 2026-11-28 09:14:02  attached 1
deploy  created 2026-11-28 11:40:37  attached 0`}</Code>
      <p>
        With tmux, the line has the same three parts, with the date in tmux&apos;s format. If you have no sessions, the
        command prints nothing.
      </p>

      <h2 id="end-a-session">End a session</h2>
      <Code>asp kill web deploy</Code>
      <p>
        This closes the session&apos;s terminal, which ends the shell and the programs running in it. With{" "}
        <code>aspd</code> you see:
      </p>
      <Code lang="text">killed deploy</Code>
      <Callout type="warning">
        <p>
          Anything still running in the session stops. Save your work first. There is no undo.
        </p>
      </Callout>

      <h2 id="common-errors">Common errors</h2>
      <h3 id="error-exists">The session already exists</h3>
      <Code lang="text">aspd: session &quot;work&quot; already exists (attach with: asp attach &lt;server&gt; work)</Code>
      <p>
        <code>asp new</code> will not replace a running session. Attach to it, or pick another name.
      </p>
      <h3 id="error-no-session">No session with that name</h3>
      <Code lang="text">aspd: no session named &quot;work&quot; (see: asp sessions &lt;server&gt;)</Code>
      <p>
        The session ended, or the name is spelled differently. Run <code>asp sessions web</code> to see what is running.
      </p>
      <h3 id="error-no-server">The server is not saved</h3>
      <Code lang="text">asp: no such server: web (see `asp ls`)</Code>
      <p>
        Session commands take the name of a saved server. Add it with <code>asp add</code>. See{" "}
        <a href="/docs/servers">Saved servers</a>.
      </p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>
          <a href="/docs/sharing">Share a session</a> with a teammate using a one-time code.
        </li>
        <li>
          <a href="/docs/files">Copy files</a> to and from the server.
        </li>
        <li>
          See every command in <a href="/docs/reference/asp">asp commands</a>.
        </li>
      </ul>
    </DocPage>
  );
}
