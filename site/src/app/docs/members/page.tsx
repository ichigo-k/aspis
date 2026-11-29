import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Planned, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Members and roles",
  description: "Give people their own login on your server as user or admin, with an optional expiry, and remove them again.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/members"
      title="Members and roles"
      lead="A member is a person with their own account on your server. You invite them with their GitHub name or an email address, pick a role, and can set an end date. Revoking takes effect at once."
    >
      <Prereqs>
        <li>
          <code>aspd</code> is installed and its sshd setup is done. See{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>. Members log in with keys that{" "}
          <code>aspd</code> writes to <code>/etc/ssh/aspd-keys</code>, and sshd only reads them after that setup.
        </li>
        <li>
          The server is saved in <code>asp ls</code> and you log in to it as the server owner or as an admin.
        </li>
        <li>
          For email invites, the enrollment endpoint is on and invitees can reach TCP port <code>7443</code>. See{" "}
          <a href="#enrollment-endpoint">The enrollment endpoint</a>.
        </li>
      </Prereqs>

      <h2 id="members-vs-sharing">Members or a shared session?</h2>
      <p>
        <a href="/docs/sharing">Sharing a session</a> lets someone into one live session for a short time, with no account
        of their own. A member gets a real unix account on the server, their own shell and their own sessions, until you
        revoke them or their time runs out.
      </p>
      <p>
        <code>aspd</code> creates each member&apos;s account with <code>useradd</code>, with a home folder and{" "}
        <code>/bin/bash</code> as the shell. It only ever changes or removes accounts it created itself. It refuses to touch
        any other account, and it never uses names like <code>root</code>, <code>admin</code>, <code>ubuntu</code> or{" "}
        <code>git</code>.
      </p>

      <h2 id="roles">Roles</h2>
      <p>There are two roles, and the server owner above them.</p>
      <div className="overflow-x-auto">
        <table>
          <thead>
            <tr>
              <th scope="col">Who</th>
              <th scope="col">What they can do</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>
                <code>user</code>
              </td>
              <td>
                Their own shell and their own sessions, and they can share those sessions. No sudo.
              </td>
            </tr>
            <tr>
              <td>
                <code>admin</code>
              </td>
              <td>
                Everything a user can do, plus: sudo (the account is added to the <code>sudo</code> or <code>wheel</code>{" "}
                group), the dashboard, Shield, inviting and revoking members, changing roles, the sign-in allow list, and
                server settings such as sign-in providers.
              </td>
            </tr>
            <tr>
              <td>owner</td>
              <td>
                Everything. <code>root</code> is always an owner. Other unix users become owners when they are listed in{" "}
                <code>owners</code> in <code>aspd</code>&apos;s <code>config.json</code>.
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p>Some actions are for the owner only, even though admins can manage members:</p>
      <ul>
        <li>Inviting someone as admin, or changing a member to admin.</li>
        <li>Changing or removing a member who is an admin.</li>
        <li>Adding, changing or removing a sign-in rule that gives admin.</li>
      </ul>
      <p>
        An admin who tries one of these gets an error such as <code>only the server owner can make an admin</code>.
      </p>

      <h2 id="invite-github">Invite someone with their GitHub keys</h2>
      <p>
        This is the quickest way. <code>aspd</code> reads the public keys the person has on GitHub, from{" "}
        <code>https://github.com/&lt;user&gt;.keys</code>, and makes their account right away. There is no code to send.
      </p>
      <Code>asp invite web github:alice</Code>
      <Code lang="text">added alice as user. They can log in with their GitHub keys: ssh alice@203.0.113.10</Code>
      <p>
        Alice can now log in with plain <code>ssh</code> and the key she already uses for GitHub. Her account is tied to her
        GitHub numeric user id, not her login name, so a renamed or reused GitHub login does not move the access to someone
        else.
      </p>
      <Callout type="note">
        <p>
          The keys are read once, when you invite. If the person adds a new key on GitHub later, it does not reach the
          server.
        </p>
      </Callout>

      <h2 id="invite-email">Invite someone by email</h2>
      <p>Use this when the person does not use GitHub, or you want them to use a new key.</p>
      <Steps>
        <Step title="Make the invite">
          <Code>asp invite web bob@example.com --for 7d</Code>
          <Code lang="text">{`Invite code: 3QXR-M7KA-PW2D-9TNF-H4LC-YB6E.H3N6RJ5YB2TQXKMA
Works once, for 48 hours. Send it to bob@example.com. They run:
  asp accept 3QXR-M7KA-PW2D-9TNF-H4LC-YB6E.H3N6RJ5YB2TQXKMA@203.0.113.10`}</Code>
          <p>
            The code works once and expires after 48 hours. The server keeps only a hash of it, so it cannot show the code
            again. If the code is lost, make a new invite.
          </p>
        </Step>
        <Step title="Send the code yourself">
          <p>
            Send the line that starts with <code>asp accept</code> to the person over chat, email or any channel you trust.
          </p>
          <Callout type="note" title="Email delivery">
            <p>
              Sending the invite email from the server through your own mail provider is planned
              <Planned />. For now <code>asp invite</code> always shows the code to you, and you pass it on.
            </p>
          </Callout>
        </Step>
        <Step title="The invitee accepts">
          <p>On their own machine, the invitee runs the command you sent:</p>
          <Code>asp accept 3QXR-M7KA-PW2D-9TNF-H4LC-YB6E.H3N6RJ5YB2TQXKMA@203.0.113.10</Code>
          <Code lang="text">{`You are bob (user) on 203.0.113.10. Access ends 2026-12-05 10:00:00.
Saved as web-01. Connect with: asp web-01`}</Code>
          <p>
            <code>asp accept</code> sends only the public half of <code>~/.ssh/id_ed25519</code>. If there is no such key,
            it makes one first and prints <code>made a new key: ...</code>. The server creates the account, installs that
            key, and the server is saved in the invitee&apos;s <code>asp ls</code> under the server&apos;s own name.
          </p>
        </Step>
      </Steps>

      <h3 id="invite-options">Options for asp invite</h3>
      <Code lang="text">{`asp invite <server> <github:user|email> [--role user|admin] [--for 7d]`}</Code>
      <Options
        rows={[
          ["github:<user>", "Add the GitHub user now, with the keys GitHub lists for them."],
          ["<email>", "Make a one-time code for that address. Nothing is sent by email yet."],
          ["--role user|admin", "The member's role. The default is user. Only the owner can invite an admin."],
          [
            "--for <time>",
            <>
              Access ends after this long: a number and <code>d</code>, <code>h</code> or <code>m</code>, like{" "}
              <code>7d</code>, <code>12h</code> or <code>90m</code>. Leave it out for no end date. For an email invite the
              time starts when the code is accepted, not when you make it.
            </>,
          ],
        ]}
      />

      <h3 id="accept-options">Options for asp accept</h3>
      <Code lang="text">{`asp accept <code>@<host>[:enrollport] [--enroll-port N]`}</Code>
      <Options
        rows={[
          ["<code>@<host>", "The whole thing you were sent: CODE.FINGERPRINT, then @ and the server's address."],
          [":enrollport", "Add this after the host when the enrollment endpoint is not on port 7443."],
          ["--enroll-port N", "The same, as a flag."],
        ]}
      />

      <h3 id="account-names">Account names</h3>
      <p>
        <code>aspd</code> picks the unix name from the GitHub login or from the part of the email before the{" "}
        <code>@</code>, in lowercase. If that name is taken or reserved, it adds a number, like <code>bob2</code>. A server can have up to
        500 members.
      </p>

      <h2 id="list">List members</h2>
      <Code>asp members web</Code>
      <Code lang="text">{`NAME   ROLE   FROM                     EXPIRES
alice  user   github:1234567           never
bob    user   email:bob@example.com    2026-12-05 10:00:00`}</Code>
      <p>
        <code>FROM</code> is the identity the member is tied to: <code>github:</code> and a GitHub numeric id,{" "}
        <code>email:</code> and an address, or <code>google:</code> and an address for people who{" "}
        <a href="/docs/sso">sign in with Google</a>. If anyone is banned from sign-in (see below), they are listed after
        the table.
      </p>

      <h2 id="role">Change a role</h2>
      <Code>asp role web alice admin</Code>
      <Code lang="text">alice is now admin</Code>
      <p>
        This adds the account to the server&apos;s <code>sudo</code> group (or <code>wheel</code> if there is no{" "}
        <code>sudo</code> group). Changing back to <code>user</code> removes it.
      </p>

      <h2 id="revoke">Remove a member</h2>
      <Code>asp revoke web bob</Code>
      <Code lang="text">removed bob</Code>
      <p>On the server, at once:</p>
      <ol>
        <li>Their login keys are removed.</li>
        <li>The account is locked and marked expired, so sshd refuses it even with a key or certificate.</li>
        <li>All of their running processes are killed.</li>
        <li>They lose sudo.</li>
        <li>Their identity is added to the sign-in ban list.</li>
      </ol>
      <p>The account&apos;s home folder is kept.</p>

      <h3 id="expiry">When access runs out</h3>
      <p>
        <code>aspd</code> checks once a minute and removes members whose time has ended, the same way as{" "}
        <code>asp revoke</code>. Between checks, sshd asks <code>aspd</code> at every login, so an expired member cannot log
        in even before they are removed.
      </p>

      <h3 id="unban">Let a removed person sign in again</h3>
      <p>
        Revoked and expired people are banned from <a href="/docs/sso">sign-in with GitHub or Google</a>, even if an
        organization or domain rule still matches them. To lift the ban, use the identity <code>asp members</code> shows:
      </p>
      <Code>asp unban web google:bob@example.com</Code>
      <Code lang="text">google:bob@example.com may sign in again (the allow list still decides)</Code>
      <p>
        Inviting the same GitHub user again with <code>asp invite</code> also lifts their ban.
      </p>

      <h2 id="enrollment-endpoint">The enrollment endpoint</h2>
      <p>
        People who accept an invite, join a shared session, or sign in with GitHub or Google have no login yet. They talk to
        a small HTTPS server inside <code>aspd</code>, the enrollment endpoint. It is kept narrow:
      </p>
      <ul>
        <li>
          It listens on TCP port <code>7443</code> on all addresses, unless you change it.
        </li>
        <li>
          It uses TLS 1.3 only, with its own self-signed certificate. There is no certificate authority. Instead, every code
          ends in <code>.FINGERPRINT</code>, a short form of that certificate&apos;s fingerprint, and <code>asp</code> refuses
          any server whose certificate does not match.
        </li>
        <li>
          It has one route, <code>POST /v1/enroll</code>, small request bodies and short timeouts.
        </li>
        <li>
          It allows 12 requests per address per minute (an IPv6 address counts as its whole /64). Addresses that Shield
          blocks are refused, and bad codes count as failures.
        </li>
      </ul>
      <p>
        The certificate is made the first time <code>aspd</code> starts and is kept in the <code>enroll</code> folder of{" "}
        <code>aspd</code>&apos;s state folder (<code>/var/lib/aspd</code> by default). Keep it: if it changes, codes already
        sent stop working and people who signed in before see a fingerprint warning.
      </p>

      <h3 id="endpoint-config">Change the port or turn it off</h3>
      <p>
        The settings are in <code>/var/lib/aspd/enroll.json</code>. A missing file means the defaults.
      </p>
      <Code lang="text" title="/var/lib/aspd/enroll.json">{`{
  "port": 7443,
  "listen": "",
  "disabled": false
}`}</Code>
      <Options
        head={["Field", "What it does"]}
        rows={[
          ["port", "The TCP port. Leave it out for 7443."],
          ["listen", "The address to listen on, host part only. Empty means all addresses."],
          [
            "disabled",
            <>
              <code>true</code> turns the endpoint off. Email invites, shared-session codes and sign-in then do not work, and{" "}
              <code>asp invite</code> and <code>asp share</code> print a warning.
            </>,
          ],
        ]}
      />
      <p>
        <code>aspd</code> reads this file when it starts, so restart <code>aspd</code> after you change it. You can also turn
        the endpoint on or off from the <a href="/docs/dashboard">dashboard</a> settings; that writes the same file and
        also needs a restart.
      </p>
      <p>
        Running the endpoint only while invites are open is planned <Planned />.
      </p>

      <h2 id="logging">What is logged</h2>
      <p>
        <code>aspd</code> writes each invite, each new member, each role change, each revoke, each expiry and each unban to
        its activity log. A bad invite code is logged with the address it came from. A new member, and anyone becoming an
        admin, also raises an alert.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <h3 id="err-endpoint-off">warning: the enrollment endpoint is off on this server</h3>
      <p>
        The code from <code>asp invite</code> has no fingerprint, so it cannot be accepted. Turn the endpoint on (see{" "}
        <a href="#endpoint-config">Change the port or turn it off</a>), restart <code>aspd</code>, and invite again.
      </p>
      <h3 id="err-incomplete">that code is incomplete / use the whole thing you were sent</h3>
      <p>
        The invitee needs the full line: <code>CODE.FINGERPRINT@host</code>. Check that the part after the dot and the{" "}
        <code>@host</code> were not cut off.
      </p>
      <h3 id="err-bad-code">invalid or expired invite code</h3>
      <p>
        The code was used already, is older than 48 hours, or has a typo. Make a new invite. If an account could not be
        created on the server, the code is not used up, and the invitee can try again.
      </p>
      <h3 id="err-fingerprint">server fingerprint does not match the invite</h3>
      <p>
        The address points to another server, or someone is in the way. <code>asp</code> stops before sending the key.
        Check the address with the person who invited you.
      </p>
      <h3 id="err-passphrase">cannot read ~/.ssh/id_ed25519 (passphrase?)</h3>
      <p>
        Your key has a passphrase and there is no <code>.pub</code> file next to it. Make the public file, then accept again:
      </p>
      <Code>ssh-keygen -y -f ~/.ssh/id_ed25519 &gt; ~/.ssh/id_ed25519.pub</Code>
      <h3 id="err-github">could not read keys for github:...</h3>
      <p>
        The GitHub user does not exist, GitHub could not be reached from the server, or the user has no public keys that{" "}
        <code>aspd</code> can use. Ask them to add a key on GitHub, or invite them by email.
      </p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>
          Let people from a GitHub organization or a Google Workspace domain join on their own:{" "}
          <a href="/docs/sso">Sign in with GitHub or Google</a>.
        </li>
        <li>
          Give someone one session for a short time instead: <a href="/docs/sharing">Share a session</a>.
        </li>
        <li>
          All flags in one place: <a href="/docs/reference/asp">asp commands</a>.
        </li>
      </ul>
    </DocPage>
  );
}
