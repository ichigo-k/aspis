import type { Metadata } from "next";
import { Callout, Code, DocPage, Options } from "../../parts";

export const metadata: Metadata = {
  title: "How it works",
  description: "How asp and aspd fit together, who checks what, and where the state lives.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/reference/how-it-works"
      title="How it works"
      lead="Aspis builds on SSH instead of replacing it. sshd still decides who gets in. aspd decides what each person may do once they are in."
    >
      <h2 id="shape">The shape</h2>
      <Code lang="text" title="Diagram">{`your laptop                          your server
-----------                          -----------------------------------------
asp  --- system ssh --------------> sshd  (checks keys and certificates)
                                      |
                                      v
                                    aspd rpc       (runs as you)
                                      |  unix socket /run/aspd/aspd.sock
                                      v
                                    aspd serve     (root, one process)
                                      |- asks the kernel who you are
                                      |- checks your role's permission
                                      '- sessions, sharing, members,
                                         sign-in, Shield, dashboard

asp join / accept / login --- HTTPS, pinned ---> enrollment endpoint :7443
                                                 (part of aspd serve)`}</Code>

      <h2 id="ssh-does-auth">sshd does the logging in</h2>
      <p>
        asp uses the <code>ssh</code>, <code>scp</code> and <code>ssh-keygen</code> programs already on your laptop. Your{" "}
        <code>~/.ssh/config</code>, agent, security keys and jump hosts keep working. On the server, <code>sshd</code> checks
        your key or certificate exactly as it always does. aspd never sees passwords or private keys.
      </p>

      <h2 id="rpc-shim">How asp talks to aspd</h2>
      <ol>
        <li>
          asp runs <code>ssh your-server aspd rpc</code>. Once sshd lets you in, <code>aspd rpc</code> runs as your Linux user.
        </li>
        <li>
          <code>aspd rpc</code> is a small relay. It connects to the daemon&apos;s unix socket and passes one JSON request
          per line through.
        </li>
        <li>
          The daemon asks the kernel which user is on the other end of the socket (<code>SO_PEERCRED</code>). That user ID is
          your identity. Nothing asp sends can change it.
        </li>
        <li>The daemon maps the user to a role and checks the permission the request needs. Then it acts.</li>
      </ol>
      <p>
        Root, and any user listed in <code>owners</code> in <code>config.json</code>, are owners and pass every check. A user
        aspd does not know gets no role, so every request is refused. Every request names a permission; there is no request
        anyone can make without one.
      </p>
      <p>
        Sessions (<code>aspd session</code>) and file copies (<code>aspd xfer</code>) do not go through the daemon. They run as
        you over SSH, so you can only reach your own sessions and files.
      </p>

      <h2 id="roles">Roles and permissions</h2>
      <p>A member has one of two roles on a server.</p>
      <div className="overflow-x-auto">
        <table>
          <thead>
            <tr>
              <th scope="col">Permission</th>
              <th scope="col">Lets you</th>
              <th scope="col">user</th>
              <th scope="col">admin</th>
            </tr>
          </thead>
          <tbody>
            <tr><td><code>shell</code></td><td>Log in to your own account</td><td>Yes</td><td>Yes</td></tr>
            <tr><td><code>sessions</code></td><td>Manage and share your own sessions</td><td>Yes</td><td>Yes</td></tr>
            <tr><td><code>sudo</code></td><td>Be in the sudo group</td><td>No</td><td>Yes</td></tr>
            <tr><td><code>dashboard</code></td><td>Open the dashboard</td><td>No</td><td>Yes</td></tr>
            <tr><td><code>shield</code></td><td>Block and unblock addresses</td><td>No</td><td>Yes</td></tr>
            <tr><td><code>members</code></td><td>Invite, revoke, change roles, edit the allow list</td><td>No</td><td>Yes</td></tr>
            <tr><td><code>settings</code></td><td>Change sign-in, Shield limits and enrollment settings</td><td>No</td><td>Yes</td></tr>
          </tbody>
        </table>
      </div>
      <p>
        Owners hold every permission. Some actions are for owners only even among admins: making someone an admin, and changing
        or removing an admin.
      </p>

      <h2 id="certificates">The certificate authority</h2>
      <p>
        On first start, aspd creates its own SSH certificate authority in <code>/var/lib/aspd/ca/</code>. After you run{" "}
        <code>aspd setup-sshd --apply</code>, sshd trusts certificates it signs. aspd hands out short-lived certificates in two
        cases:
      </p>
      <Options
        head={["Who", "What the certificate allows"]}
        rows={[
          [
            "Guest (asp join)",
            "Logs in as the session owner, but can only run aspd guest for that one session. It lasts at most 30 minutes, and never longer than the invite.",
          ],
          [
            "Member signing in (asp login)",
            "A normal login to the member's own account. It lasts at most 12 hours, and never past the member's end date.",
          ],
        ]}
      />
      <p>
        A certificate is not the only check. At every certificate login, sshd runs <code>aspd principals</code>, which reads
        aspd&apos;s state and refuses accounts that were revoked or have expired. So removing someone works at once, even if
        their certificate has time left. No aspd certificate lasts longer than 7 days.
      </p>

      <h2 id="enrollment">The enrollment endpoint</h2>
      <p>
        People with no login yet need one door: guests, invited people, and people signing in with GitHub or Google. That door
        is an HTTPS endpoint on port <code>7443</code> with a single route.
      </p>
      <ul>
        <li>It uses TLS 1.3 with aspd&apos;s own self-signed certificate.</li>
        <li>
          Every code aspd gives out ends in the certificate&apos;s fingerprint (<code>CODE.FINGERPRINT</code>). asp checks the
          fingerprint before it sends anything, so there is no certificate authority to trust and no room for someone in the
          middle.
        </li>
        <li>
          It is rate limited per address, and Shield blocks addresses that keep failing. See <a href="/docs/shield">Shield</a>.
        </li>
        <li>You can turn it off with <code>enroll.json</code> or from the dashboard.</li>
      </ul>

      <h2 id="state">Where the state lives</h2>
      <p>
        Everything aspd knows lives in <code>/var/lib/aspd</code> on your server, as JSON files with mode <code>0600</code>,
        written atomically. Only the daemon writes them. Client secrets for GitHub and Google sign-in are encrypted at rest. See{" "}
        <a href="/docs/reference/aspd#files">aspd files and folders</a> for the full list.
      </p>
      <p>
        On your laptop, asp keeps saved servers in <code>~/.ssh/aspis_config</code> and adds one{" "}
        <code>Include aspis_config</code> line to <code>~/.ssh/config</code>. It never rewrites your own entries.
      </p>

      <h2 id="activity-log">The activity log</h2>
      <p>
        aspd writes what happens to <code>/var/lib/aspd/activity.log</code>, one JSON event per line: logins and failed
        logins, shares, joins and kicks, invites and enrollments, role changes, revokes, blocks, settings changes and alerts.
        When a guest types a command in a shared session, the log records it with the guest&apos;s name, and the session shows
        a line like <code>alice ran: ls</code>. The log removes values that look like secrets.
      </p>

      <h2 id="no-cloud">No cloud</h2>
      <p>
        There is no Aspis server and no account to create. asp talks only to your servers, over SSH or the pinned enrollment
        endpoint. GitHub and Google sign-in use an OAuth app you create yourself. Update checks ask GitHub Releases for the
        latest version; set <code>ASPIS_NO_UPDATE_CHECK=1</code> to turn them off.
      </p>
      <Callout type="note">
        <p>
          The dashboard page loads one script (Alpine.js) from <code>unpkg.com</code> in your browser. The dashboard itself is
          served by aspd on the server&apos;s <code>127.0.0.1</code> and reached through an SSH tunnel.
        </p>
      </Callout>
    </DocPage>
  );
}
