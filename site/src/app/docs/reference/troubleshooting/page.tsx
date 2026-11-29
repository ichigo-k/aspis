import type { Metadata } from "next";
import { Callout, Code, DocPage } from "../../parts";

export const metadata: Metadata = {
  title: "Troubleshooting",
  description: "Real asp and aspd error messages, what causes each one, and how to fix it.",
};

// One error: a heading, the message as asp or aspd prints it, then cause and fix.
function Err({ id, title, msg, cause, children }: { id: string; title: string; msg: string; cause: React.ReactNode; children: React.ReactNode }) {
  return (
    <>
      <h3 id={id}>{title}</h3>
      <Code lang="text" title="Message">{msg}</Code>
      <p>
        <strong>Cause:</strong> {cause}
      </p>
      <div className="[&>*+*]:mt-3">
        <p className="font-semibold">Fix:</p>
        {children}
      </div>
    </>
  );
}

export default function Page() {
  return (
    <DocPage
      href="/docs/reference/troubleshooting"
      title="Troubleshooting"
      lead={
        <>
          Find the message you see, then read what causes it and how to fix it. Messages that start with <code>asp:</code> come
          from your laptop. Messages that start with <code>aspd:</code> come from the server.
        </>
      }
    >
      <Callout type="tip">
        <p>
          In the messages below, <code>your-server</code> stands for the saved server name and <code>work</code> for a session
          name. Your output shows your own names.
        </p>
      </Callout>

      <h2 id="saved-servers">Saved servers</h2>

      <Err
        id="no-such-server"
        title="No such server"
        msg="asp: no such server: your-server (see `asp ls`, add with `asp add`)"
        cause={
          <>
            The name is not saved. asp also treats any first word that is not a command as a server name, so a typo in a command
            (<code>asp sesions</code>) gives this message too.
          </>
        }
      >
        <p>Check the names with <code>asp ls</code>, or save the server:</p>
        <Code>asp add your-server you@203.0.113.10</Code>
      </Err>

      <Err
        id="server-already-exists"
        title="Server already exists"
        msg="asp: server already exists: your-server (run `asp rm your-server` first)"
        cause="A server with that name is already saved."
      >
        <p>Pick another name, or remove the old entry first with <code>asp rm your-server</code>.</p>
      </Err>

      <Err
        id="name-is-a-command"
        title="Name is an asp command"
        msg={`asp: "ls" is an asp command, pick another name`}
        cause={<>A server with that name could never be reached with <code>asp &lt;name&gt;</code>.</>}
      >
        <p>Choose a name that is not a command word.</p>
      </Err>

      <Err
        id="not-implemented"
        title="Not implemented yet"
        msg="asp: not implemented yet"
        cause={
          <>
            The command is listed in <code>asp help</code> but is not built. Today that is <code>block</code>,{" "}
            <code>unblock</code>, <code>blocked</code>, <code>allow-ip</code> and <code>audit</code>.
          </>
        }
      >
        <p>
          See <a href="/docs/shield">Shield</a> for what you can do from the dashboard instead.
        </p>
      </Err>

      <h2 id="reaching-aspd">Reaching aspd on the server</h2>
      <p>
        Commands such as <code>asp share</code>, <code>asp members</code>, <code>asp configure</code> and <code>asp dash</code>{" "}
        run <code>aspd rpc</code> on the server over SSH. These are the errors you see when that does not work.
      </p>

      <Err
        id="aspd-not-installed"
        title="aspd is not installed"
        msg="asp: aspd is not installed on your-server"
        cause={
          <>
            The server&apos;s shell could not find <code>aspd</code>. A non-interactive SSH command often has a shorter{" "}
            <code>PATH</code> than your login shell, so an <code>aspd</code> in <code>~/.local/bin</code> may not be found.
          </>
        }
      >
        <p>
          Install <code>aspd</code> on the server, preferably in <code>/usr/local/bin</code>. Check with:
        </p>
        <Code>ssh your-server command -v aspd</Code>
        <p>
          See <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </p>
      </Err>

      <Err
        id="aspd-not-running"
        title="aspd is not running"
        msg="asp: your-server: exit status 1: aspd: aspd is not running (cannot reach /run/aspd/aspd.sock): ..."
        cause={
          <>
            <code>aspd</code> is installed, but the daemon (<code>aspd serve</code>) is not running, so there is no socket.
          </>
        }
      >
        <p>Start the daemon on the server:</p>
        <Code>sudo aspd serve</Code>
        <p>
          It runs in the foreground and stops when its terminal closes. Keep it running under <code>tmux</code>,{" "}
          <code>nohup</code> or your own systemd unit.
        </p>
      </Err>

      <Err
        id="permission-denied-batch"
        title="Permission denied when asp calls aspd"
        msg="asp: your-server: exit status 255: you@203.0.113.10: Permission denied (publickey,password)."
        cause={
          <>
            asp calls <code>aspd rpc</code> with SSH&apos;s <code>BatchMode</code> on, so ssh cannot stop to ask for a
            password or passphrase. Plain <code>asp your-server</code> may still work because it can ask.
          </>
        }
      >
        <p>
          Log in with a key that needs no prompt: load it into <code>ssh-agent</code>, or make a key with{" "}
          <code>asp keys new</code> and add its public half to the server. Test with:
        </p>
        <Code>ssh -o BatchMode=yes your-server true</Code>
      </Err>

      <Err
        id="requires-permission"
        title="Requires a permission"
        msg="asp: forbidden: members.list requires members permission"
        cause={
          <>
            Your account on the server does not have the role for this action. Members, sign-in settings, Shield and the
            dashboard need the <code>admin</code> role or owner rights.
          </>
        }
      >
        <p>
          Ask an owner to run <code>asp role your-server &lt;member&gt; admin</code>. See{" "}
          <a href="/docs/reference/how-it-works#roles">Roles and permissions</a>.
        </p>
      </Err>

      <Err
        id="unknown-method"
        title="Unknown method"
        msg={`asp: not_found: unknown method "dash.open"`}
        cause={
          <>
            The server&apos;s <code>aspd</code> does not offer that call. Either it is older than your <code>asp</code>, or
            the feature is turned off on the server (for example the dashboard in <code>dash.json</code>).
          </>
        }
      >
        <p>
          Update <code>aspd</code> on the server and restart <code>aspd serve</code>. <code>aspd version</code> shows the
          version and the upgrade command.
        </p>
      </Err>

      <Err
        id="config-permission-denied"
        title="config.json permission denied"
        msg="aspd: open /var/lib/aspd/config.json: permission denied"
        cause={
          <>
            Older <code>aspd</code> builds tried to read root&apos;s config file when <code>aspd rpc</code> ran as a normal
            user. Current code no longer does this.
          </>
        }
      >
        <p>Update <code>aspd</code> on the server.</p>
      </Err>

      <h2 id="sessions">Sessions</h2>

      <Err
        id="connection-lost-retrying"
        title="Connection lost, retrying"
        msg={`asp: connection lost, retrying in 1s (try 1/30)
asp: connection lost; gave up after 30 tries`}
        cause="The SSH connection dropped. asp waits (1 second, doubling up to 15 seconds) and attaches again. After 30 failed tries in a row it stops."
      >
        <p>
          The session keeps running on the server. When your network is back, run{" "}
          <code>asp attach your-server work</code>.
        </p>
      </Err>

      <Err
        id="session-already-exists"
        title="Session already exists"
        msg={`aspd: session "work" already exists (attach with: asp attach <server> work)`}
        cause="A session with that name is already running."
      >
        <Code>asp attach your-server work</Code>
      </Err>

      <Err
        id="no-session-named"
        title="No session named"
        msg={`aspd: no session named "work" (see: asp sessions <server>)`}
        cause={<>The session ended, or the name is wrong. Typing <code>exit</code> in a session ends it for good.</>}
      >
        <p>
          List your sessions with <code>asp sessions your-server</code>, or start a new one with{" "}
          <code>asp new your-server work</code>. <code>asp sessions</code> prints nothing when you have none.
        </p>
      </Err>

      <Err
        id="bad-session-name"
        title="Bad session name"
        msg={`asp: bad session name "my work" (use letters, digits, . _ -)`}
        cause="Session names go into a command on the server, so only safe characters are allowed."
      >
        <p>Use letters, digits, dot, underscore and dash, for example <code>my-work</code>.</p>
      </Err>

      <Err
        id="session-host-did-not-start"
        title="Session host did not start"
        msg="aspd: session host did not start (see /tmp/aspd-1000/work.log)"
        cause="The background process that owns the shell did not come up within 5 seconds."
      >
        <p>Read the log file named in the message on the server. It holds the reason.</p>
      </Err>

      <Err
        id="session-dir-open"
        title="Session folder is open to other users"
        msg="aspd: /tmp/aspd-1000 is open to other users (mode 755)"
        cause={
          <>
            aspd only trusts your session folder when it is a real folder, owned by you, with mode <code>0700</code>.
          </>
        }
      >
        <p>On the server, as that user:</p>
        <Code>chmod 700 /tmp/aspd-$(id -u)</Code>
      </Err>

      <h3 id="pasted-commands">Pasted asp commands run on the server</h3>
      <p>
        If you paste several <code>asp</code> lines at once, the first <code>asp new</code> attaches to the session and the
        rest are typed into the server&apos;s shell, which has no <code>asp</code>. Run session commands one at a time.
      </p>

      <h3 id="no-aspd-no-tmux">Neither aspd nor tmux on the server</h3>
      <p>
        Without <code>aspd</code>, sessions fall back to <code>tmux</code>. If the server has neither, the server&apos;s shell
        reports that <code>tmux</code> was not found. Install <code>aspd</code> (or <code>tmux</code>) on the server.
      </p>

      <h2 id="file-transfer">File transfer</h2>

      <Err
        id="using-scp"
        title="aspd not available, using scp"
        msg="asp: aspd not available on your-server, using scp (no resume)"
        cause={<>The server has no <code>aspd</code>, or one too old for the transfer protocol.</>}
      >
        <p>
          The copy still works through <code>scp</code>, but a cut copy starts over. Install or update <code>aspd</code> on
          the server to get resume.
        </p>
      </Err>

      <Err
        id="resuming"
        title="Resuming after a drop"
        msg={`asp: <reason>; resuming in 1s (try 1/30)
asp: connection lost; gave up after 30 tries: <reason>`}
        cause="The connection dropped during a copy. asp reconnects and carries on from where it stopped, up to 30 tries in a row."
      >
        <p>Nothing to do while it retries. If it gives up, run the same command again; it resumes.</p>
      </Err>

      <Err
        id="push-wrong-direction"
        title="push or pull in the wrong direction"
        msg={`asp: push copies local files to <server>:<path> (use asp cp for other copies)
asp: pull copies <server>:<path> to a local path (use asp cp for other copies)`}
        cause={
          <>
            <code>push</code> only goes from your laptop to one saved server, and <code>pull</code> only the other way.
          </>
        }
      >
        <p>
          Swap the arguments, or use <code>asp cp</code>, which takes any scp-style source and target.
        </p>
      </Err>

      <Err
        id="openssh-missing"
        title="Cannot run ssh"
        msg="asp: cannot run ssh (is OpenSSH installed?): ..."
        cause={<>asp uses your system&apos;s <code>ssh</code>, <code>scp</code> and <code>ssh-keygen</code>, and could not find them.</>}
      >
        <p>
          Install the OpenSSH client. On Windows, turn on the &quot;OpenSSH Client&quot; optional feature. See{" "}
          <a href="/docs/getting-started/install">Install</a>.
        </p>
      </Err>

      <h2 id="port-forwarding">Port forwarding</h2>

      <Err
        id="local-port-not-free"
        title="Local port is not free"
        msg="asp: local port 5432 is not free: ..."
        cause="Something on your laptop already listens on that port."
      >
        <p>Use a different local port and keep the remote one:</p>
        <Code>asp fwd your-server 15432:5432</Code>
      </Err>

      <Err
        id="forward-lost"
        title="Forward lost, reconnecting"
        msg="asp: forward lost, reconnecting in 1s (try 1/30)"
        cause="The SSH connection behind the forward dropped. asp starts it again. A forward that stayed up for over a minute resets the count."
      >
        <p>Nothing to do. Press Ctrl-C to stop the forward.</p>
      </Err>

      <Err
        id="bad-port"
        title="Bad port"
        msg={`asp: bad port "80a"`}
        cause="A port must be a number from 1 to 65535."
      >
        <p>
          Write <code>&lt;port&gt;</code> or <code>&lt;local&gt;:&lt;remote&gt;</code>, like <code>8080</code> or{" "}
          <code>8080:80</code>.
        </p>
      </Err>

      <h2 id="sharing-and-invites">Sharing and invites</h2>

      <Err
        id="enrollment-off"
        title="Enrollment endpoint is off"
        msg={`warning: the enrollment endpoint is off on this server, so a guest cannot join with this code.
warning: the enrollment endpoint is off on this server, so this code cannot be accepted.`}
        cause={
          <>
            The server&apos;s enrollment endpoint is turned off (<code>&quot;disabled&quot;: true</code> in{" "}
            <code>/var/lib/aspd/enroll.json</code>, or switched off in the dashboard). Guests and invited people need it.
          </>
        }
      >
        <p>Turn it back on in the dashboard&apos;s Settings, then make a new code.</p>
      </Err>

      <Err
        id="code-incomplete"
        title="Code is incomplete"
        msg={`asp: that code is incomplete: use the whole thing the owner sent, CODE.FINGERPRINT
asp: use the whole thing you were sent: CODE.FINGERPRINT@host`}
        cause="Part of the code is missing. The part after the dot is the server's fingerprint, which asp checks."
      >
        <p>Copy the whole code from the message you were sent, including the part after the dot.</p>
      </Err>

      <Err
        id="fingerprint-mismatch"
        title="Fingerprint does not match"
        msg="asp: could not join: server fingerprint does not match the invite (wrong server, or someone is in the way)"
        cause="The server that answered is not the one that made the code. The address may be wrong, or someone may be in the way."
      >
        <p>
          Check the host name or address with the person who sent the code. Do not work around this check. If the server was
          reinstalled, ask for a new code.
        </p>
      </Err>

      <Err
        id="invalid-or-expired-code"
        title="Invalid or expired code"
        msg={`asp: could not join: forbidden: invalid or expired invite code
asp: could not accept: forbidden: invalid or expired invite code`}
        cause="The code is wrong, was already used (every code works once), or has expired."
      >
        <p>
          Ask for a new code. A share code lasts 30 minutes unless the owner chose <code>--minutes</code>. An invite code lasts
          48 hours.
        </p>
      </Err>

      <Err
        id="guest-name-in-use"
        title="Guest name in use"
        msg="asp: could not join: invalid: that guest name is in use in this session; pick another with --as"
        cause="Another guest in the session already has your name."
      >
        <p>
          Join with another name: <code>asp join your-server work --code &lt;code&gt; --as alex2</code>.
        </p>
      </Err>

      <Err
        id="session-has-ended"
        title="Session has ended"
        msg={`asp: not_found: no live session "work"
asp: could not join: not_found: the session has ended`}
        cause="The session you are sharing or joining is not running."
      >
        <p>
          The owner starts it again with <code>asp new your-server work</code> and makes a new code.
        </p>
      </Err>

      <Err
        id="blocked"
        title="Blocked"
        msg="asp: could not join: forbidden: blocked"
        cause={
          <>
            Shield blocked your address at the enrollment endpoint after too many failed tries (by default 10 in 10 minutes
            block it for 15 minutes), or an admin blocked it.
          </>
        }
      >
        <p>
          Wait for the block to end, or ask an admin to unblock you in the dashboard. See <a href="/docs/shield">Shield</a>.
        </p>
      </Err>

      <Err
        id="too-many-requests"
        title="Too many requests"
        msg="asp: could not join: forbidden: too many requests; wait a minute"
        cause="The enrollment endpoint allows 12 requests per address per minute."
      >
        <p>Wait a minute and try again.</p>
      </Err>

      <h3 id="enroll-port-unreachable">Connection refused or timed out on port 7443</h3>
      <p>
        If <code>asp join</code>, <code>asp accept</code> or <code>asp login</code> fails with &quot;connection refused&quot; or
        &quot;i/o timeout&quot;, your laptop cannot reach the enrollment endpoint. Check that <code>aspd serve</code> is running
        and that the server&apos;s firewall (and your cloud provider&apos;s) lets TCP port <code>7443</code> in. If the server
        uses another port, pass <code>--enroll-port</code>.
      </p>

      <h3 id="guest-permission-denied">Guest gets Permission denied after joining</h3>
      <p>
        If <code>asp join</code> gets a certificate but <code>ssh</code> then says <code>Permission denied</code>, the
        server&apos;s <code>sshd</code> does not trust aspd&apos;s certificates yet. The owner runs this on the server, then
        reloads <code>sshd</code>:
      </p>
      <Code>{`sudo aspd setup-sshd --apply
sudo systemctl reload sshd`}</Code>

      <Err
        id="no-host-key"
        title="Server did not send its host key"
        msg="note: the server did not send its SSH host key, so ssh will ask you to confirm it."
        cause="aspd could not read the server's SSH host key, so asp cannot pre-trust it for you."
      >
        <p>Check the host key fingerprint with the server owner before you answer yes.</p>
      </Err>

      <Err
        id="cannot-read-key"
        title="Cannot read your key"
        msg="asp: cannot read ~/.ssh/id_ed25519 (passphrase?): run ssh-keygen -y -f ~/.ssh/id_ed25519 > ~/.ssh/id_ed25519.pub and try again"
        cause={
          <>
            <code>asp accept</code> needs your public key. Your private key has a passphrase and there is no <code>.pub</code>{" "}
            file next to it.
          </>
        }
      >
        <p>Run the <code>ssh-keygen</code> line from the message, then run <code>asp accept</code> again.</p>
      </Err>

      <h2 id="sign-in">Sign in with GitHub or Google</h2>

      <Err
        id="unknown-server-pin"
        title="asp does not know this server yet"
        msg="asp: asp does not know this server yet: add --pin <PIN> (the server owner can read it from aspd)"
        cause="The first time you sign in to a server, asp needs its fingerprint (pin) to check it is talking to the right machine."
      >
        <p>
          Get the pin from the server owner and pass it once with <code>--pin</code>. asp remembers it after a successful
          sign-in. The pin is the same fingerprint that appears after the dot in any invite or share code from that server.
        </p>
      </Err>

      <Err
        id="pin-differs"
        title="Pin differs from the remembered one"
        msg="asp: WARNING: you gave a pin for your-server:7443 that differs from the one asp remembers."
        cause="The pin you passed does not match the one asp saved from an earlier sign-in."
      >
        <p>
          Check the pin with the owner. If the server really has a new one, remove that line from{" "}
          <code>known_enroll.json</code> in asp&apos;s config folder (the message prints the full path) and try again.
        </p>
      </Err>

      <Err
        id="fingerprint-changed"
        title="Fingerprint changed since your last login"
        msg="asp: WARNING: the fingerprint of your-server:7443 changed since your last login."
        cause="The server's certificate is not the one asp saw before. Either the server was reinstalled or someone is in the way. asp did not sign in."
      >
        <p>
          Only if you are sure it is the same server: get the new pin from the owner, remove the server&apos;s line from{" "}
          <code>known_enroll.json</code>, and run <code>asp login --pin &lt;PIN&gt;</code> again.
        </p>
      </Err>

      <Err
        id="sign-in-not-set-up"
        title="Sign-in is not set up"
        msg="asp: could not start sign-in: forbidden: sign-in with github is not set up on this server"
        cause="The server has no OAuth app for that provider."
      >
        <p>
          An admin runs <code>asp configure your-server github</code>. See{" "}
          <a href="/docs/sso">Sign in with GitHub or Google</a>.
        </p>
      </Err>

      <Err
        id="not-allowed"
        title="Not allowed on this server"
        msg="asp: sign-in failed: forbidden: you are not allowed on this server"
        cause="No allow rule matches your GitHub or Google account."
      >
        <p>
          An admin adds a rule, for example <code>asp allow your-server github:alex</code>.
        </p>
      </Err>

      <Err
        id="access-removed"
        title="Access removed or ended"
        msg={`asp: sign-in failed: forbidden: your access was removed; ask an admin
asp: sign-in failed: forbidden: your access has ended; ask an admin`}
        cause="You were revoked, or your access reached its end date. Your identity is now on the sign-in ban list."
      >
        <p>
          An admin lifts it with <code>asp unban your-server &lt;identity&gt;</code>. <code>asp members</code> lists banned
          identities.
        </p>
      </Err>

      <Err
        id="sign-in-timed-out"
        title="Sign-in timed out"
        msg="asp: sign-in failed: timed out: the code expired before you approved it. Run asp login again"
        cause="You did not approve the code on GitHub or Google in time."
      >
        <p>Run <code>asp login</code> again and approve the new code.</p>
      </Err>

      <Err
        id="too-many-sign-ins"
        title="Too many sign-ins in progress"
        msg="asp: could not start sign-in: forbidden: too many sign-ins in progress; try again in a few minutes"
        cause="The server limits how many sign-ins can wait for approval at once."
      >
        <p>Wait a few minutes and try again.</p>
      </Err>

      <h2 id="setup-sshd">aspd setup-sshd</h2>

      <Err
        id="apply-needs-root"
        title="--apply needs root"
        msg="aspd: --apply needs root (try: sudo aspd setup-sshd --apply)"
        cause={<>Writing to <code>/etc/ssh</code> needs root.</>}
      >
        <Code>sudo aspd setup-sshd --apply</Code>
      </Err>

      <h3 id="sudo-command-not-found">sudo: aspd: command not found</h3>
      <p>
        The install script puts <code>aspd</code> in <code>~/.local/bin</code> when it cannot write to{" "}
        <code>/usr/local/bin</code>, and <code>sudo</code> does not search your own folders. Copy it to a system folder:
      </p>
      <Code>sudo cp ~/.local/bin/aspd /usr/local/bin/aspd</Code>

      <Err
        id="no-include"
        title="sshd_config does not include sshd_config.d"
        msg="aspd: /etc/ssh/sshd_config does not include sshd_config.d; add this line to it yourself:"
        cause={
          <>
            aspd only writes a drop-in file, and your <code>sshd_config</code> does not read drop-in files. aspd never edits{" "}
            <code>sshd_config</code> itself.
          </>
        }
      >
        <p>
          Either add the lines aspd printed to <code>/etc/ssh/sshd_config</code> yourself, or add an{" "}
          <code>Include /etc/ssh/sshd_config.d/*.conf</code> line near the top and run <code>aspd setup-sshd --apply</code>{" "}
          again. Then check with <code>sudo sshd -t</code> and reload <code>sshd</code>.
        </p>
      </Err>

      <Err
        id="sshd-rejected"
        title="sshd rejected the change"
        msg="aspd: sshd rejected the change, so it was removed: ..."
        cause={<><code>sshd -t</code> found a problem with the new file. aspd removed it, so <code>sshd</code> is unchanged.</>}
      >
        <p>
          Read the <code>sshd</code> output after the message. Older <code>aspd</code> builds wrote a quoted program path that{" "}
          <code>sshd</code> refused with &quot;must be an absolute path&quot;; update <code>aspd</code> if you see that.
        </p>
      </Err>

      <Err
        id="path-has-space"
        title="aspd path has a space"
        msg={`aspd: aspd path "/opt/my tools/aspd" has a space; sshd cannot run it. Install aspd to /usr/local/bin/aspd`}
        cause="sshd cannot run a principals command whose path holds a space."
      >
        <p>Install <code>aspd</code> at <code>/usr/local/bin/aspd</code> and run the command from there.</p>
      </Err>

      <Callout type="warning">
        <p>
          After you reload <code>sshd</code>, keep your current login open and test a new login in a second terminal before
          you log out.
        </p>
      </Callout>

      <h2 id="dashboard">Dashboard</h2>

      <Err
        id="dashboard-permission"
        title="Dashboard permission"
        msg="asp: forbidden: dash.open requires dashboard permission"
        cause={<>The dashboard is for admins and owners. A member with the <code>user</code> role cannot open it.</>}
      >
        <p>Ask an owner to make you an admin, or open it from an owner account.</p>
      </Err>

      <Err
        id="tunnel-did-not-come-up"
        title="Tunnel did not come up"
        msg="asp: the tunnel did not come up; see the ssh message above"
        cause="ssh could not open the local port forward within 20 seconds."
      >
        <p>Read the ssh message printed above it. Try another local port with <code>asp dash your-server --port 9480</code>.</p>
      </Err>

      <Err
        id="signed-out"
        title="Signed out in the browser"
        msg="signed out; run asp dash again"
        cause={<>The dashboard link works once and only for two minutes, and closing <code>asp dash</code> ends the session.</>}
      >
        <p>Run <code>asp dash your-server</code> again.</p>
      </Err>

      <h2 id="members">Members</h2>

      <Err
        id="owner-only"
        title="Only the owner can do this"
        msg={`asp: forbidden: only the server owner can make an admin
asp: forbidden: only the server owner can change an admin
asp: forbidden: only the server owner can remove an admin`}
        cause="Admins can manage members, but only owners can create, change or remove admins."
      >
        <p>
          Run it as root or as a user listed in <code>owners</code> in <code>/var/lib/aspd/config.json</code>.
        </p>
      </Err>

      <Err
        id="members-need-linux"
        title="Members need a Linux or Mac server"
        msg="asp: internal: members need a Linux/Mac server"
        cause="Members get their own system accounts, which aspd can only create on Linux or macOS."
      >
        <p>Run <code>aspd serve</code> on a Linux server, as root.</p>
      </Err>
    </DocPage>
  );
}
