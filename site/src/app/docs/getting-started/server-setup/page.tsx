import type { Metadata } from "next";
import { Callout, Code, DocPage, Prereqs, Step, Steps } from "../../parts";

export const metadata: Metadata = {
  title: "Set up a server",
  description: "Install aspd on a Linux server, run it with systemd, and let sshd trust its certificates.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/getting-started/server-setup"
      title="Set up a server"
      lead="Five steps on a Linux server: install aspd, put it in /usr/local/bin, start it, let sshd trust it, and connect from your laptop."
    >
      <Prereqs>
        <li>A Linux server on amd64 or arm64 that you can already reach with <code>ssh</code>.</li>
        <li>An account with <code>sudo</code>.</li>
        <li>systemd, for <code>systemd-run</code> and <code>systemctl</code>.</li>
        <li>
          OpenSSH server with an <code>Include</code> of <code>/etc/ssh/sshd_config.d/</code> in{" "}
          <code>/etc/ssh/sshd_config</code>. Recent Debian, Ubuntu and Fedora have this line by default.
        </li>
        <li>
          <code>asp</code> on your laptop. See <a href="/docs/getting-started/install">Install</a>.
        </li>
      </Prereqs>

      <h2 id="what-you-need-aspd-for">What needs aspd</h2>
      <p>You can skip parts of this guide, depending on what you want to use:</p>
      <ul>
        <li>
          <strong>Plain connect</strong> (<code>asp web</code>) needs nothing on the server. It runs <code>ssh</code>.
        </li>
        <li>
          <strong>Sessions</strong> and <strong>resumable copies</strong> need <code>aspd</code> on the server&apos;s{" "}
          <code>PATH</code> (steps 1 and 2). They do not need the background service. Without <code>aspd</code>, sessions fall
          back to <code>tmux</code> and copies fall back to <code>scp</code>.
        </li>
        <li>
          <strong>Shared sessions, members and sign-in</strong> need all five steps: the background service and sshd trusting
          aspd&apos;s certificates.
        </li>
      </ul>

      <h2 id="set-up">Set up the server</h2>
      <p>Run steps 1 to 4 on the server. Run step 5 on your laptop.</p>
      <Steps>
        <Step title="Install aspd">
          <Code>{`curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh -s -- --server`}</Code>
          <p>
            The script downloads <code>aspd</code> for your CPU, checks it against <code>checksums.txt</code>, and installs it
            without <code>sudo</code>. As a normal user that means <code>~/.local/bin/aspd</code>.
          </p>
        </Step>
        <Step title="Put it in /usr/local/bin">
          <Code>{`sudo install -m 0755 ~/.local/bin/aspd /usr/local/bin/aspd`}</Code>
          <p>This matters for two reasons:</p>
          <ul>
            <li>
              <code>asp</code> runs commands like <code>aspd session new</code> over a non-interactive <code>ssh</code>, which
              often does not read your shell profile. <code>/usr/local/bin</code> is on the default <code>PATH</code>, so{" "}
              <code>asp</code> finds <code>aspd</code> for every user.
            </li>
            <li>
              sshd runs <code>aspd</code> as root to check certificate logins. sshd wants that program root-owned, and the path
              cannot contain spaces.
            </li>
          </ul>
          <Callout type="note">
            <p>
              If you ran step 1 as root, the script already installed to <code>/usr/local/bin/aspd</code>. Skip this step.
            </p>
          </Callout>
        </Step>
        <Step title="Start the service">
          <Code>{`sudo systemd-run --unit=aspd /usr/local/bin/aspd serve`}</Code>
          <p>
            <code>aspd serve</code> is the background service. Run as root, it keeps its state in <code>/var/lib/aspd</code> and
            listens on the socket <code>/run/aspd/aspd.sock</code>. On first start it creates its certificate authority in{" "}
            <code>/var/lib/aspd/ca</code> and starts writing <code>/var/lib/aspd/activity.log</code>.
          </p>
          <p>
            It also opens the enrollment endpoint on TCP port 7443. Guests and new members talk to this port when they join, so
            open it in your firewall if you plan to share sessions or invite people.
          </p>
          <Callout type="warning">
            <p>
              <code>systemd-run</code> makes a temporary unit. It does not start again after a reboot. Run this step again after
              the server restarts.
            </p>
          </Callout>
        </Step>
        <Step title="Let sshd trust aspd">
          <Code>{`sudo aspd setup-sshd --apply && sudo systemctl reload ssh`}</Code>
          <p>
            This writes one file, <code>/etc/ssh/sshd_config.d/50-aspd.conf</code>, checks it with <code>sshd -t</code>, and
            reloads sshd. See <a href="#what-setup-sshd-changes">What setup-sshd changes</a> below.
          </p>
          <p>
            On Debian and Ubuntu the sshd unit is called <code>ssh</code>. On Fedora, RHEL and similar systems it is called{" "}
            <code>sshd</code>, so use <code>sudo systemctl reload sshd</code> there.
          </p>
          <Callout type="danger">
            <p>
              Keep your current login open. Open a second terminal and check that <code>ssh you@your-server</code> still works
              before you close the first one.
            </p>
          </Callout>
        </Step>
        <Step title="Connect from your laptop">
          <Code>{`asp add web you@your-server && asp web`}</Code>
          <p>
            <code>asp add</code> saves the server as <code>web</code>. <code>asp web</code> connects to it. See{" "}
            <a href="/docs/servers">Saved servers</a>.
          </p>
        </Step>
      </Steps>

      <h2 id="what-setup-sshd-changes">What setup-sshd changes</h2>
      <p>
        <code>aspd setup-sshd</code> never edits <code>/etc/ssh/sshd_config</code> and never reloads sshd itself. Without{" "}
        <code>--apply</code> it only prints what it would write. To see it first:
      </p>
      <Code>{`sudo aspd setup-sshd`}</Code>
      <p>With <code>aspd</code> in <code>/usr/local/bin</code> and the default state folder, the file looks like this:</p>
      <Code lang="text" title="/etc/ssh/sshd_config.d/50-aspd.conf">{`# Managed by aspd (aspd setup-sshd). Lets sshd accept certificates signed by aspd.
TrustedUserCAKeys "/var/lib/aspd/ca/user_ca.pub"
AuthorizedPrincipalsCommand /usr/local/bin/aspd principals --state "/var/lib/aspd" %u
AuthorizedPrincipalsCommandUser root
AuthorizedKeysFile .ssh/authorized_keys /etc/ssh/aspd-keys/%u`}</Code>
      <ul>
        <li>
          <code>TrustedUserCAKeys</code> lets sshd accept certificates signed by aspd&apos;s certificate authority. Guests in a
          shared session and members who sign in log in with these.
        </li>
        <li>
          <code>AuthorizedPrincipalsCommand</code> asks <code>aspd</code> at every certificate login whether that account may
          still log in. This is how revoke, expiry and kick take effect before a certificate runs out.
        </li>
        <li>
          <code>AuthorizedKeysFile</code> keeps each user&apos;s <code>~/.ssh/authorized_keys</code> and adds the root-owned folder{" "}
          <code>/etc/ssh/aspd-keys</code>, where aspd writes members&apos; keys.
        </li>
      </ul>
      <p>
        With <code>--apply</code> it must run as root. It checks that <code>sshd_config</code> includes{" "}
        <code>sshd_config.d</code>, writes the file, and runs <code>sshd -t</code>. If sshd rejects the file, aspd removes it
        again. On success it prints:
      </p>
      <Code lang="text">{`wrote /etc/ssh/sshd_config.d/50-aspd.conf
Now reload sshd:  systemctl reload sshd   (keep your current login open until you have tested)`}</Code>
      <p>
        Running it again when nothing changed prints <code>already set up: /etc/ssh/sshd_config.d/50-aspd.conf</code>.
      </p>
      <Callout type="note">
        <p>
          Run <code>setup-sshd</code> with <code>sudo</code>, even for the preview. As a normal user <code>aspd</code> uses a
          state folder in your home (<code>~/.local/state/aspd</code>), so the paths it shows would not match the root service.
        </p>
      </Callout>

      <h3 id="undo-setup-sshd">Undo step 4</h3>
      <p>Remove the file and reload sshd:</p>
      <Code>{`sudo rm /etc/ssh/sshd_config.d/50-aspd.conf && sudo systemctl reload ssh`}</Code>
      <p>Certificate logins for guests and members stop working. Normal key and password logins are not affected.</p>

      <h2 id="check-it-works">Check that it works</h2>
      <p>Check the service:</p>
      <Code>{`systemctl status aspd
ls -l /run/aspd/aspd.sock`}</Code>
      <p>Read its output, including any startup errors:</p>
      <Code>{`sudo journalctl -u aspd`}</Code>
      <p>Check that the program is on the default <code>PATH</code> and see its version:</p>
      <Code>{`aspd version`}</Code>
      <p>From your laptop, start a session. If it opens, <code>asp</code> found <code>aspd</code> on the server:</p>
      <Code>{`asp new web work`}</Code>
      <p>
        To stop the service, run <code>sudo systemctl stop aspd</code>.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <h3 id="err-needs-root">--apply needs root</h3>
      <Code lang="text">{`aspd: --apply needs root (try: sudo aspd setup-sshd --apply)`}</Code>
      <p>Run the command with <code>sudo</code>.</p>
      <h3 id="err-no-include">sshd_config does not include sshd_config.d</h3>
      <Code lang="text">{`aspd: /etc/ssh/sshd_config does not include sshd_config.d; add this line to it yourself:`}</Code>
      <p>
        Your <code>sshd_config</code> has no <code>Include</code> line for the drop-in folder, so aspd wrote nothing. It prints
        the settings after this message. Either add <code>Include /etc/ssh/sshd_config.d/*.conf</code> near the top of{" "}
        <code>/etc/ssh/sshd_config</code> and run step 4 again, or add the printed settings to <code>sshd_config</code> yourself.
      </p>
      <h3 id="err-sshd-rejected">sshd rejected the change</h3>
      <Code lang="text">{`aspd: sshd rejected the change, so it was removed: ...`}</Code>
      <p>
        <code>sshd -t</code> failed with the new file, so aspd deleted it. Your sshd config is as it was. The output after the
        message is what <code>sshd -t</code> said.
      </p>
      <h3 id="err-space-in-path">aspd path has a space</h3>
      <p>
        sshd cannot run a program whose path has a space. Install <code>aspd</code> to <code>/usr/local/bin/aspd</code> (step 2)
        and run step 4 from there.
      </p>
      <h3 id="err-tmux-fallback">Sessions use tmux instead of aspd</h3>
      <p>
        If <code>asp new</code> starts <code>tmux</code>, or says <code>tmux</code> is not found, the non-interactive shell on the
        server cannot find <code>aspd</code>. Do step 2, then check with <code>ssh web command -v aspd</code> from your laptop.
      </p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>Follow the <a href="/docs/getting-started/quickstart">Quickstart</a> for your first session, copy and share.</li>
        <li>Read about <a href="/docs/sessions">sessions</a> and <a href="/docs/sharing">sharing</a>.</li>
        <li>See every server command in <a href="/docs/reference/aspd">aspd commands</a>.</li>
      </ul>
    </DocPage>
  );
}
