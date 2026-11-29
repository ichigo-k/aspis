import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Share a session",
  description: "Let someone into one live session with a one-time code, see who is in it, and remove them.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/sharing"
      title="Share a session"
      lead="Give a teammate a one-time code. They join one live session on your server and nothing else: no shell of their own, no port forwarding, no other sessions."
    >
      <Prereqs>
        <li>
          <code>asp</code> on your laptop and <code>aspd</code> on the server. See{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </li>
        <li>
          The server is saved in <code>asp ls</code>, and you have a live session on it, started with{" "}
          <code>asp new</code>. See <a href="/docs/sessions">Sessions</a>.
        </li>
        <li>
          The enrollment endpoint is on and the guest can reach it. It listens on TCP port <code>7443</code> by default, so
          open that port in your firewall.
        </li>
        <li>
          The guest has <code>asp</code> and <code>ssh</code> installed. They do not need an account on your server.
        </li>
      </Prereqs>

      <h2 id="how-it-works">How sharing works</h2>
      <p>
        <code>asp share</code> asks <code>aspd</code> on your server for an invite code. The code has two parts,{" "}
        <code>CODE.FINGERPRINT</code>:
      </p>
      <ul>
        <li>
          <code>CODE</code> is a random one-time secret. The server stores only a hash of it, and it works once.
        </li>
        <li>
          <code>FINGERPRINT</code> is the fingerprint of the enrollment endpoint&apos;s TLS certificate. The guest&apos;s{" "}
          <code>asp</code> refuses to talk to a server whose certificate does not match it, so nobody in between can pose as
          your server.
        </li>
      </ul>
      <p>
        When the guest runs <code>asp join</code>, their <code>asp</code> makes a new key pair in a private temporary folder
        and sends the code and the public key to the enrollment endpoint. If the code is good, the server signs a short-lived
        SSH certificate for that key and sends it back with the server&apos;s SSH host key. <code>asp</code> then runs{" "}
        <code>ssh</code> with that certificate and checks the host key it was given. When the guest leaves, the temporary
        folder with the key and certificate is deleted.
      </p>
      <p>The certificate is locked down:</p>
      <ul>
        <li>
          It has a forced command, <code>aspd guest</code>, which attaches to your one session and does nothing else. The
          guest never gets a shell.
        </li>
        <li>It allows a terminal, but no port forwarding, no agent forwarding, no X11 and no rc files.</li>
        <li>
          It logs in as your account, because that is where the session runs. The forced command means the guest can only
          reach the session, not your account.
        </li>
      </ul>

      <h2 id="share">Share a session</h2>
      <Steps>
        <Step title="Make an invite code">
          <p>
            On your laptop, name the saved server and the session. This example shares the session <code>work</code> on the
            server <code>web</code>:
          </p>
          <Code>asp share web work</Code>
          <p>You see the code, when it expires, and the command the guest should run:</p>
          <Code lang="text">{`Invite code: K7QM-2XPA-9DFT-W4LC.H3N6RJ5YB2TQXKMA
Guest can type. Works once. Expires 2026-11-28 15:30:00.
Guest runs: asp join <server-address> work --code K7QM-2XPA-9DFT-W4LC.H3N6RJ5YB2TQXKMA`}</Code>
          <p>
            If the server&apos;s enrollment endpoint uses a port other than <code>7443</code>, the last line also has{" "}
            <code>--enroll-port N</code>.
          </p>
        </Step>
        <Step title="Send the code to your guest">
          <p>
            Send the whole code, including the part after the dot, over chat or any channel you trust. Tell them the address
            of your server, for example <code>203.0.113.10</code>. Anyone who has the code can use it until it is used or
            expires, so do not post it in public.
          </p>
        </Step>
        <Step title="The guest joins">
          <p>On their own machine, the guest runs the command you sent, with your server&apos;s address:</p>
          <Code>asp join 203.0.113.10 work --code K7QM-2XPA-9DFT-W4LC.H3N6RJ5YB2TQXKMA</Code>
          <p>
            <code>asp</code> prints a short line and opens the session:
          </p>
          <Code lang="text">joining work as bob (you can type). Ctrl-b then d leaves.</Code>
          <p>
            To leave, the guest presses <kbd>Ctrl-b</kbd> then <kbd>d</kbd>. Your session keeps running.
          </p>
        </Step>
      </Steps>

      <h3 id="share-options">Options for asp share</h3>
      <Code lang="text">{`asp share <server> <session> [--read-only] [--minutes N]`}</Code>
      <Options
        rows={[
          ["--read-only", "The guest can watch but not type. Their keystrokes are dropped on the server."],
          [
            "--minutes N",
            <>
              How long the code stays valid, from 1 to 1440 minutes (24 hours). The default is 30 minutes.
            </>,
          ],
        ]}
      />

      <h3 id="join-options">Options for asp join</h3>
      <Code lang="text">{`asp join <host> <session> --code <code> [--as <name>] [--enroll-port N] [-p <ssh port>]`}</Code>
      <Options
        rows={[
          ["<host>", "The server's address or host name. This is not a saved server name: the guest usually has none."],
          ["--code <code>", "The whole invite code, CODE.FINGERPRINT."],
          [
            "--as <name>",
            <>
              The name others see in the session. The default is your local user name. Letters, digits, <code>.</code>{" "}
              <code>_</code> and <code>-</code>, up to 32 characters; other characters become <code>-</code>.
            </>,
          ],
          ["--enroll-port N", "The enrollment endpoint's port, if it is not 7443."],
          ["-p <ssh port>", "The server's SSH port, if it is not 22."],
        ]}
      />

      <h2 id="what-guests-can-do">What a guest can and cannot do</h2>
      <p>A guest can:</p>
      <ul>
        <li>See the session&apos;s output live, from the moment they join.</li>
        <li>
          Type into the session, unless you shared it with <code>--read-only</code>.
        </li>
      </ul>
      <p>A guest cannot:</p>
      <ul>
        <li>Join again with the same code after leaving. The code works once, so you send a new one.</li>
        <li>See what happened in the session before they joined. Scrollback is not sent to guests.</li>
        <li>Open a shell, start other sessions, or attach to any other session.</li>
        <li>Forward ports, forward an agent, or use X11.</li>
        <li>Change the terminal size. Only your window decides it.</li>
        <li>
          Use your name or the name of another guest already in the session. <code>asp join</code> refuses such a name and
          the code stays valid, so they can try again with <code>--as</code>.
        </li>
      </ul>
      <Callout type="warning">
        <p>
          A guest who can type is typing into your shell, as your user. Anything you could run, they can run inside that
          session. Use <code>--read-only</code> when the guest only needs to watch.
        </p>
      </Callout>

      <h3 id="attribution">Who typed what</h3>
      <p>
        When a guest presses Enter, everyone in the session sees a dimmed line that names them and shows what they typed:
      </p>
      <Code lang="text">[bob ran: systemctl status nginx]</Code>
      <p>
        <code>aspd</code> sees keystrokes, not what the shell finally runs. If the guest used history, tab completion or the
        arrow keys, the line is marked as edited and shows only the characters they typed:
      </p>
      <Code lang="text">[bob ran (line was edited, shown as typed): sudo sys]</Code>
      <p>Control characters are removed from this line, so a guest cannot use it to send escape sequences to your terminal.</p>

      <h2 id="lifetime">Code and certificate lifetime</h2>
      <ul>
        <li>
          The invite code expires after 30 minutes, or after the time you set with <code>--minutes</code> (at most 24
          hours). It stops working the first time someone uses it.
        </li>
        <li>
          The certificate the guest gets is valid for the time left on the code, capped at 30 minutes and never less than
          one minute. A long <code>--minutes</code> gives the guest longer to redeem the code, not a longer certificate.
        </li>
        <li>
          A wrong, used or expired code all get the same answer, <code>invalid or expired invite code</code>, so someone
          guessing learns nothing. Bad codes count as failures for the address that sent them.
        </li>
      </ul>

      <h2 id="who">See who is in a session</h2>
      <Code>asp who web work</Code>
      <p>This prints one guest name per line, or:</p>
      <Code lang="text">no guests</Code>

      <h2 id="revoke">Remove guests</h2>
      <h3 id="kick">Remove one guest</h3>
      <p>
        Use the name <code>asp who</code> shows:
      </p>
      <Code>asp kick web work bob</Code>
      <Code lang="text">removed bob from work</Code>
      <p>
        The guest is disconnected at once and sees <code>[you were removed from the session]</code>. That name cannot
        attach to this session again while it runs, even with a certificate that has not expired yet or with a new code.
      </p>

      <h3 id="unshare">Stop sharing</h3>
      <Code>asp unshare web work</Code>
      <Code lang="text">stopped sharing work; removed 2 guest(s)</Code>
      <p>
        <code>asp unshare</code> cancels every open invite code for the session, removes every guest, and closes the session
        to guests. A guest whose connection dropped, or who has a certificate they have not used yet, is refused too. The
        next <code>asp share</code> for that session opens it to guests again.
      </p>
      <p>
        If the session itself ends, guests see <code>[the session ended]</code>.
      </p>

      <h2 id="logging">What is logged</h2>
      <p>
        <code>aspd</code> writes these events to its activity log: each invite you make (with whether it is read-only and
        when it expires), each guest who joins (with their name and address), each kick, and each unshare. A bad invite code
        is logged as a failed login, with the address it came from.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <h3 id="err-endpoint-off">warning: the enrollment endpoint is off</h3>
      <p>
        <code>asp share</code> printed{" "}
        <code>warning: the enrollment endpoint is off on this server, so a guest cannot join with this code.</code> The code
        has no fingerprint part, so <code>asp join</code> cannot use it. Turn the endpoint back on (see{" "}
        <a href="/docs/members#enrollment-endpoint">The enrollment endpoint</a>) and make a new code.
      </p>
      <h3 id="err-no-session">no live session</h3>
      <p>
        You can only share a session that is running in <code>aspd</code> on that server. Check with{" "}
        <code>asp sessions web</code>, or start one with <code>asp new web work</code>.
      </p>
      <h3 id="err-incomplete">that code is incomplete</h3>
      <p>
        The guest sent only part of the code. They need the whole thing, <code>CODE.FINGERPRINT</code>, including the part
        after the dot.
      </p>
      <h3 id="err-fingerprint">server fingerprint does not match the invite</h3>
      <p>
        The server that answered on the enrollment port is not the one that made the code. Either the address is wrong, or
        someone is in the way. <code>asp</code> stops and sends nothing more. Check the address with the owner.
      </p>
      <h3 id="err-bad-code">invalid or expired invite code</h3>
      <p>
        The code was already used, has expired, was cancelled with <code>asp unshare</code>, or has a typo. Ask the owner
        for a new one.
      </p>
      <h3 id="err-name">that guest name is in use in this session</h3>
      <p>
        Someone in the session already has that name, or it is the owner&apos;s name. Run the same command again with{" "}
        <code>--as</code> and another name. The code still works.
      </p>
      <h3 id="err-rate">too many requests; wait a minute</h3>
      <p>The enrollment endpoint allows a few requests per address per minute. Wait a minute and try again.</p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>
          To give someone their own login instead of one session, see <a href="/docs/members">Members and roles</a>.
        </li>
        <li>
          For all flags in one place, see <a href="/docs/reference/asp">asp commands</a>.
        </li>
      </ul>
    </DocPage>
  );
}
