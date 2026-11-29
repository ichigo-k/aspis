import type { Metadata } from "next";
import { Callout, Code, DocPage, Options } from "../../parts";

export const metadata: Metadata = {
  title: "aspd commands",
  description: "Every aspd subcommand, which ones need root, and where aspd keeps its state, socket and logs.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/reference/aspd"
      title="aspd commands"
      lead="aspd is the helper that runs on your Linux server. You start one long-running process with aspd serve. The other subcommands are run for you by asp over SSH, or by sshd."
    >
      <h2 id="summary">Summary</h2>
      <p>
        <code>aspd</code>, <code>aspd help</code>, <code>aspd -h</code> and <code>aspd --help</code> print the list of
        subcommands.
      </p>
      <div className="overflow-x-auto">
        <table>
          <thead>
            <tr>
              <th scope="col">Subcommand</th>
              <th scope="col">Run by</th>
              <th scope="col">Runs as</th>
            </tr>
          </thead>
          <tbody>
            <tr><td><code>serve</code></td><td>You</td><td>root (see below)</td></tr>
            <tr><td><code>setup-sshd</code></td><td>You, once</td><td>any user to preview, root for <code>--apply</code></td></tr>
            <tr><td><code>version</code></td><td>You</td><td>any user</td></tr>
            <tr><td><code>rpc</code></td><td>asp, over SSH</td><td>the logged-in user</td></tr>
            <tr><td><code>session</code></td><td>asp, over SSH</td><td>the logged-in user</td></tr>
            <tr><td><code>xfer</code></td><td>asp, over SSH</td><td>the logged-in user</td></tr>
            <tr><td><code>guest</code></td><td>sshd, as a guest&apos;s forced command</td><td>the session owner&apos;s account</td></tr>
            <tr><td><code>principals</code></td><td>sshd, at each certificate login</td><td>root</td></tr>
          </tbody>
        </table>
      </div>

      <h2 id="serve">aspd serve</h2>
      <Code>sudo aspd serve</Code>
      <p>
        Starts the aspd daemon. It opens the control socket, the enrollment endpoint and the dashboard, and keeps running in
        the foreground until you stop it (Ctrl-C or SIGTERM). Only this process writes aspd&apos;s state.
      </p>
      <ul>
        <li>
          <strong>As root</strong> it uses <code>/var/lib/aspd</code> for state and <code>/run/aspd/aspd.sock</code> for the
          socket. This is the normal setup. Adding members creates Linux accounts, which needs root.
        </li>
        <li>
          <strong>As a normal user</strong> it uses <code>~/.local/state/aspd</code> and a socket inside it, so you can try it
          without sudo.
        </li>
        <li>On first start it creates the state folder, the activity log and the certificate authority.</li>
      </ul>
      <p>What it listens on:</p>
      <Options
        head={["Listener", "Where"]}
        rows={[
          ["Control socket", <><code>/run/aspd/aspd.sock</code>. Anyone may connect; aspd asks the kernel who the caller is.</>],
          ["Enrollment endpoint", <>HTTPS on port <code>7443</code>, all addresses. For <code>asp join</code>, <code>asp accept</code> and <code>asp login</code>.</>],
          ["Dashboard", <>HTTP on <code>127.0.0.1:7480</code> only. Reached through <code>asp dash</code>.</>],
        ]}
      />
      <Callout type="note">
        <p>
          aspd does not install a system service yet. If you close the terminal that runs <code>aspd serve</code>, aspd stops.
          Run it under <code>tmux</code>, <code>nohup</code> or your own systemd unit until a service command exists.
        </p>
      </Callout>

      <h2 id="setup-sshd">aspd setup-sshd</h2>
      <Code>{`sudo aspd setup-sshd
sudo aspd setup-sshd --apply`}</Code>
      <p>
        Makes <code>sshd</code> trust aspd&apos;s certificates. Shared sessions and GitHub or Google sign-in need this. Without{" "}
        <code>--apply</code> it only prints the file it would write. Run it with <code>sudo</code> so the paths it prints are the
        ones the root daemon uses.
      </p>
      <p>
        With <code>--apply</code> (root only) it writes one file, <code>/etc/ssh/sshd_config.d/50-aspd.conf</code>, then runs{" "}
        <code>sshd -t</code>. If <code>sshd</code> rejects the result, the file is removed again. It never edits{" "}
        <code>sshd_config</code> and never reloads <code>sshd</code>; you do that yourself:
      </p>
      <Code>systemctl reload sshd</Code>
      <p>The file sets:</p>
      <Options
        head={["Line", "Why"]}
        rows={[
          ["TrustedUserCAKeys", <>Trust certificates signed by <code>/var/lib/aspd/ca/user_ca.pub</code>.</>],
          ["AuthorizedPrincipalsCommand", <>Ask <code>aspd principals</code> at every certificate login whether the account is still allowed.</>],
          ["AuthorizedPrincipalsCommandUser root", "That check runs as root so it can read aspd's state."],
          ["AuthorizedKeysFile", <>Your usual <code>.ssh/authorized_keys</code>, plus <code>/etc/ssh/aspd-keys/%u</code>, where aspd writes members&apos; keys.</>],
        ]}
      />
      <p>
        <code>/etc/ssh/sshd_config</code> must include <code>sshd_config.d/</code>. Most current distributions do. aspd must
        be installed at a path with no spaces, such as <code>/usr/local/bin/aspd</code>.
      </p>

      <h2 id="version">aspd version</h2>
      <Code>aspd version</Code>
      <p>
        Prints the version. In a terminal it also checks for a newer release and, if there is one, prints the command that
        upgrades it. Set <code>ASPIS_NO_UPDATE_CHECK=1</code> to skip the check.
      </p>

      <h2 id="rpc">aspd rpc</h2>
      <p>
        The control channel. asp runs <code>ssh your-server aspd rpc</code> for commands like <code>asp share</code>,{" "}
        <code>asp members</code> and <code>asp dash</code>. It runs as you, connects to the daemon&apos;s socket, and passes
        one JSON request per line in each direction. If no root daemon socket exists, it looks for a daemon run by your own
        user. You do not run it by hand.
      </p>

      <h2 id="session">aspd session</h2>
      <Code>{`aspd session new <name>
aspd session attach <name>
aspd session ls
aspd session kill <name>`}</Code>
      <p>
        The session keeper behind <code>asp new</code>, <code>asp attach</code>, <code>asp sessions</code> and{" "}
        <code>asp kill</code>. It runs as you, so you only ever reach your own sessions. It does not need <code>aspd serve</code>.
        Each session is a background process that owns the shell. Inside a session, press <code>Ctrl-b</code> then{" "}
        <code>d</code> to detach; <code>Ctrl-b</code> twice sends one <code>Ctrl-b</code> to the program.
      </p>
      <p>
        Sockets live in <code>/tmp/aspd-&lt;uid&gt;/</code>, which must be owned by you with mode <code>0700</code>. There is
        also an internal <code>aspd session host</code> verb that the keeper starts for each session.
      </p>

      <h2 id="xfer">aspd xfer</h2>
      <p>
        The server end of <code>asp push</code>, <code>asp pull</code> and <code>asp cp</code>. asp starts it with{" "}
        <code>ssh your-server aspd xfer</code> and speaks the resumable transfer protocol over standard input and output. It runs
        as you and needs no daemon or socket.
      </p>

      <h2 id="guest">aspd guest</h2>
      <Code>{`aspd guest <owner> <session> <name> [ro]`}</Code>
      <p>
        Internal. It is the forced command inside a guest&apos;s certificate from <code>asp share</code>. It joins that one
        session and nothing else, so a guest never gets a shell. <code>ro</code> makes it read-only.
      </p>

      <h2 id="principals">aspd principals</h2>
      <Code>{`aspd principals --state <dir> <user>`}</Code>
      <p>
        Internal. <code>sshd</code> runs it as <code>AuthorizedPrincipalsCommand</code> at every certificate login. It prints
        the user name if that account may still log in, and nothing if not, so revoking a member or reaching their end date
        takes effect before their certificate runs out.
      </p>

      <h2 id="files">Files and folders</h2>
      <p>Paths for a daemon run as root. A normal user&apos;s daemon uses <code>~/.local/state/aspd</code> instead.</p>
      <Options
        head={["Path", "What it holds"]}
        rows={[
          ["/var/lib/aspd/", "State folder. Created with mode 0700."],
          ["config.json", <>Optional settings: <code>socket</code>, <code>server_name</code>, <code>owners</code> (extra unix users with owner rights; root always is one).</>],
          ["activity.log", "The activity log: one JSON event per line (logins, shares, invites, blocks, settings changes)."],
          ["ca/user_ca, ca/user_ca.pub", "The certificate authority key and its public half, which sshd trusts."],
          ["secrets/", "OAuth client secrets, encrypted at rest."],
          ["members/", "Members, and the accounts aspd created."],
          ["share/invites.json", "Open share codes."],
          ["sso.json", "GitHub and Google sign-in settings and allow rules."],
          ["enroll/", "The enrollment endpoint's TLS certificate and key."],
          ["enroll.json", <>Optional: <code>disabled</code>, <code>port</code>, <code>listen</code> for the enrollment endpoint.</>],
          ["dash.json", <>Optional: <code>disabled</code>, <code>port</code> for the dashboard.</>],
          ["shield.json", "Shield limits saved from the dashboard."],
          ["/run/aspd/aspd.sock", "Control socket."],
          ["/etc/ssh/sshd_config.d/50-aspd.conf", <>Written by <code>aspd setup-sshd --apply</code>.</>],
          ["/etc/ssh/aspd-keys/", "Members' public keys, one file per account."],
          ["/tmp/aspd-<uid>/", "Each user's session sockets."],
        ]}
      />

      <h2 id="logs">Logs</h2>
      <ul>
        <li>
          <strong>Activity log:</strong> <code>/var/lib/aspd/activity.log</code>. What people did. The dashboard&apos;s{" "}
          <strong>Activity</strong> page reads it.
        </li>
        <li>
          <strong>Daemon errors:</strong> <code>aspd serve</code> writes them to standard error, starting with{" "}
          <code>aspd:</code>. Where they end up depends on how you run it (your terminal, a <code>nohup</code> file, or the
          journal under your own systemd unit).
        </li>
        <li>
          <strong>Session start errors:</strong> if a session fails to start, aspd points to a log file next to its socket in{" "}
          <code>/tmp/aspd-&lt;uid&gt;/</code>.
        </li>
      </ul>

      <h2 id="environment">Environment variables</h2>
      <Options
        head={["Variable", "What it does"]}
        rows={[
          ["ASPD_STATE", "Use this state folder instead of the default."],
          ["ASPD_SOCKET", "Use this socket path instead of the default."],
          ["ASPIS_NO_UPDATE_CHECK=1", "Turn off the update check in aspd version (and in asp)."],
        ]}
      />
    </DocPage>
  );
}
