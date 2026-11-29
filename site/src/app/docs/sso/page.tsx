import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Sign in with GitHub or Google",
  description: "Use your own GitHub or Google OAuth app so people sign in with asp login and get a short-lived SSH certificate.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/sso"
      title="Sign in with GitHub or Google"
      lead="Bring your own GitHub or Google OAuth app. People you allow run asp login, approve the sign-in in their browser, and get a 12-hour SSH certificate for their own account on your server."
    >
      <Prereqs>
        <li>
          <code>aspd</code> is installed and its sshd setup is done. See{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </li>
        <li>
          The server is saved in <code>asp ls</code>, and you log in to it as the server owner or an admin. See{" "}
          <a href="/docs/members#roles">Roles</a>.
        </li>
        <li>
          The enrollment endpoint is on and people can reach TCP port <code>7443</code>. See{" "}
          <a href="/docs/members#enrollment-endpoint">The enrollment endpoint</a>.
        </li>
        <li>
          The server can reach <code>github.com</code> and <code>api.github.com</code> (for GitHub), or{" "}
          <code>oauth2.googleapis.com</code> and <code>openidconnect.googleapis.com</code> (for Google), over HTTPS.
        </li>
        <li>A GitHub account or a Google Cloud project where you can create an OAuth app.</li>
      </Prereqs>

      <h2 id="how-it-works">How sign-in works</h2>
      <p>
        There is no Aspis sign-in service. The OAuth app is yours, and its secret stays on your server. Sign-in uses the
        OAuth device flow, so the person signing in only needs a browser, on any device.
      </p>
      <ol>
        <li>
          The person runs <code>asp login your-server</code>. <code>asp</code> connects to the enrollment endpoint and checks
          its certificate against a pinned fingerprint.
        </li>
        <li>
          <code>aspd</code> starts a device flow with GitHub or Google and sends back a web address and a short code.
        </li>
        <li>The person opens the address, enters the code, and approves.</li>
        <li>
          <code>asp</code> makes a new key pair in a private temporary folder and keeps asking the server until the sign-in
          is approved, refused, or expires.
        </li>
        <li>
          <code>aspd</code> asks the provider who the person is and checks the allow list. With no matching rule, the answer
          is no.
        </li>
        <li>
          If a rule matches, <code>aspd</code> finds their member account or creates one, and signs a certificate for the
          new key. <code>asp</code> runs <code>ssh</code> with it.
        </li>
      </ol>

      <h2 id="create-github-app">Create a GitHub OAuth app</h2>
      <Steps>
        <Step title="Make a new OAuth app">
          <p>
            On GitHub, open your settings (or your organization&apos;s settings), then <strong>Developer settings</strong>,{" "}
            <strong>OAuth Apps</strong>, and make a new OAuth app. Give it a name and a homepage URL. GitHub asks for a
            callback URL too; the device flow does not use it.
          </p>
        </Step>
        <Step title="Turn on the device flow">
          <p>
            In the app&apos;s settings, tick <strong>Enable Device Flow</strong> and save. Without it, sign-in fails at the
            first step.
          </p>
        </Step>
        <Step title="Copy the client ID and make a client secret">
          <p>Note the client ID, and generate a client secret. You give both to the server in the next section.</p>
        </Step>
      </Steps>
      <p>
        <code>aspd</code> asks GitHub for the <code>read:user</code> scope, so it can read the person&apos;s user id and
        login. When you have any <code>github-org:</code> rule, it also asks for <code>read:org</code>, to check membership.
      </p>

      <h2 id="create-google-client">Create a Google OAuth client</h2>
      <Steps>
        <Step title="Open the credentials page">
          <p>
            In the Google Cloud console, pick or create a project, and open <strong>APIs &amp; Services</strong>, then{" "}
            <strong>Credentials</strong>. If Google asks you to set up the OAuth consent screen first, do that.
          </p>
        </Step>
        <Step title="Create an OAuth client ID for limited-input devices">
          <p>
            Create an OAuth client ID. For the application type, pick the one for TVs and limited input devices: that is
            the type Google allows to use the device flow.
          </p>
        </Step>
        <Step title="Copy the client ID and secret">
          <p>You give both to the server in the next section.</p>
        </Step>
      </Steps>
      <p>
        <code>aspd</code> asks Google for the <code>openid email profile</code> scopes.
      </p>

      <h2 id="configure">Give the app to your server</h2>
      <p>On your laptop, name the saved server and the provider:</p>
      <Code>asp configure web github</Code>
      <p>
        <code>asp</code> asks for the client ID, then for the secret. On a terminal the secret is not shown as you type:
      </p>
      <Code lang="text">{`Client ID: Iv1.0123456789abcdef
Client secret (hidden):
github sign-in is set up on web.
Setup hint: create a GitHub OAuth app with device flow enabled, then use its client id and secret.`}</Code>
      <p>
        To script it, pass the client ID as a flag and pipe the secret in on one line. There is no flag that takes the
        secret itself, so it never shows up in your shell history or the process list.
      </p>
      <Code>{`asp configure web google --client-id 1234-abc.apps.googleusercontent.com --secret-stdin < google-secret.txt`}</Code>
      <p>To see which providers are set up, leave out the provider:</p>
      <Code>asp configure web</Code>
      <Code lang="text">{`github: configured
google: not configured`}</Code>

      <h3 id="configure-options">Options for asp configure</h3>
      <Code lang="text">{`asp configure <server> [github|google] [--client-id X] [--secret-stdin]`}</Code>
      <Options
        rows={[
          ["github | google", "The provider to set up. Leave it out to see the status of both."],
          ["--client-id X", "The OAuth client ID. Without it, asp asks for it."],
          ["--secret-stdin", "Read the client secret as one line from standard input, even on a terminal."],
        ]}
      />

      <h3 id="secrets">Where the secret is kept</h3>
      <p>
        The client ID goes in <code>sso.json</code> in <code>aspd</code>&apos;s state folder (<code>/var/lib/aspd</code> by
        default). That file holds no secrets. The client secret goes only to the secret store,{" "}
        <code>/var/lib/aspd/secrets/secrets.json</code>, where each value is encrypted with AES-256-GCM. The key is a
        separate file, <code>secrets.key</code>, readable only by root. <code>asp</code> never prints the secret, and
        running <code>asp configure</code> again replaces it.
      </p>
      <p>
        Setting up a provider needs the admin role. It is written to the activity log, without the secret.
      </p>

      <h2 id="allow">Say who may sign in</h2>
      <p>
        Sign-in is closed until you add a rule. Each rule says who it matches and which role a new member gets. The default
        role is <code>user</code>.
      </p>
      <Code>{`asp allow web github:alice
asp allow web github-org:acme/ops
asp allow web google:@example.com --role user`}</Code>
      <Code lang="text">{`allowed github:alice as user
allowed github-org:acme/ops as user
note: everyone this rule matches, now or later, can sign in and get their own account.
allowed google:@example.com as user
note: everyone this rule matches, now or later, can sign in and get their own account.`}</Code>

      <h3 id="rule-forms">Rule forms</h3>
      <Options
        head={["Rule", "Who it matches"]}
        rows={[
          [
            "github:<user>",
            <>
              One GitHub user. <code>aspd</code> looks up the user&apos;s numeric id when you add the rule, and matches on
              that id. If the login is renamed or later taken by someone else, the rule still means the same person.
            </>,
          ],
          [
            "github-org:<org>",
            "Every active member of a GitHub organization, checked at each sign-in.",
          ],
          ["github-org:<org>/<team>", "Every active member of one team in that organization."],
          [
            "google:@<domain>",
            <>
              Google accounts on that domain with a verified email address, where Google also reports the account as part
              of that domain&apos;s Google Workspace. A personal Gmail address with the same ending does not match.
            </>,
          ],
        ]}
      />
      <Callout type="warning">
        <p>
          An organization, team or domain rule lets in everyone it matches, now and in the future. Each of them gets their
          own unix account the first time they sign in.
        </p>
      </Callout>

      <h3 id="allow-list">List and remove rules</h3>
      <Code>asp allow web --list</Code>
      <Code lang="text">{`KIND           VALUE        ROLE
github         alice        user
github-org     acme/ops     user
google-domain  example.com  user`}</Code>
      <Code>asp allow web --remove github-org:acme/ops</Code>
      <Code lang="text">removed rule github-org:acme/ops</Code>
      <p>
        Removing a rule stops new sign-ins through it. People who already joined stay members; remove them with{" "}
        <code>asp revoke</code>. See <a href="/docs/members#revoke">Remove a member</a>.
      </p>

      <h3 id="allow-options">Options for asp allow</h3>
      <Code lang="text">{`asp allow <server> <rule> [--role user|admin] | --list | --remove <rule>`}</Code>
      <Options
        rows={[
          ["<rule>", "Add the rule, or change its role if it exists."],
          ["--role user|admin", "The role for people who join through this rule. Only the owner can give admin."],
          ["--list", "Show all rules."],
          ["--remove <rule>", "Remove a rule."],
        ]}
      />

      <h3 id="roles-and-rules">How roles are picked</h3>
      <ul>
        <li>If more than one rule matches, the person gets the highest role: admin wins over user.</li>
        <li>
          The role from a rule is used only when the member account is created. A member who signs in again keeps their
          current role. Change it with <code>asp role</code>.
        </li>
        <li>
          People who were revoked, or whose time ran out, are refused even if a rule still matches. Lift that with{" "}
          <code>asp unban</code>. See <a href="/docs/members#unban">Let a removed person sign in again</a>.
        </li>
      </ul>

      <h2 id="login">Sign in</h2>
      <p>
        The person signing in needs <code>asp</code> and your server&apos;s pin, the fingerprint of its enrollment endpoint.
        The pin is the part after the dot in any code <code>asp invite</code> or <code>asp share</code> gives you on that
        server, 16 letters and digits. Send it to them with the address.
      </p>
      <Steps>
        <Step title="Sign in the first time with the pin">
          <Code>asp login 203.0.113.10 --pin H3N6-RJ5Y-B2TQ-XKMA</Code>
          <p>For Google, add the provider:</p>
          <Code>asp login 203.0.113.10 --provider google --pin H3N6-RJ5Y-B2TQ-XKMA</Code>
        </Step>
        <Step title="Approve in the browser">
          <p>
            <code>asp</code> shows where to go and which code to enter:
          </p>
          <Code lang="text">{`Open https://github.com/login/device and enter code WDJB-MJHT
Waiting for you to approve...`}</Code>
          <p>Open the address on any device, enter the code, and approve the app.</p>
        </Step>
        <Step title="You are in">
          <p>
            Once you approve, <code>asp</code> saves the server and opens an SSH session:
          </p>
          <Code lang="text">{`saved as web-01 (asp web-01 to connect with your own key later).
signed in as alice (user).`}</Code>
        </Step>
      </Steps>
      <p>
        <code>asp</code> remembers the pin for that address in <code>known_enroll.json</code> in its config folder, so next
        time you only run:
      </p>
      <Code>asp login 203.0.113.10</Code>

      <h3 id="login-options">Options for asp login</h3>
      <Code lang="text">{`asp login <host> [--provider github|google] [--pin <PIN>] [--enroll-port N] [-p <ssh port>]`}</Code>
      <Options
        rows={[
          ["<host>", "The server's address or host name."],
          ["--provider github|google", "Which provider to sign in with. The default is github."],
          [
            "--pin <PIN>",
            "The server's pin. Needed the first time. Dashes and case do not matter. If asp already remembers a different pin for this address, it stops.",
          ],
          ["--enroll-port N", "The enrollment endpoint's port, if it is not 7443."],
          ["-p <ssh port>", "The server's SSH port, if it is not 22."],
        ]}
      />

      <h2 id="certificate">The certificate</h2>
      <ul>
        <li>
          It is valid for 12 hours. If the member&apos;s access ends sooner (see <code>--for</code> in{" "}
          <a href="/docs/members#invite-options">Members and roles</a>), it ends then instead.
        </li>
        <li>It logs in as the member&apos;s own account and allows a terminal. It does not allow port or agent forwarding.</li>
        <li>
          The key and certificate live in a temporary folder that is deleted when <code>ssh</code> exits. To connect again,
          run <code>asp login</code> again.
        </li>
        <li>
          sshd asks <code>aspd</code> at every login, so a member you revoke is refused at once, even with a certificate
          that has not run out.
        </li>
        <li>
          Members made through sign-in have no SSH keys on the server; they always come in with a certificate.
        </li>
      </ul>
      <p>
        Each sign-in is written to the activity log with the provider, identity and address. A refused sign-in is logged as
        a failed login and counts against that address. A new member, and a sign-in from a new address, raise an alert.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <h3 id="err-no-pin">asp does not know this server yet</h3>
      <p>
        This is the first sign-in to that address. Run <code>asp login</code> again with <code>--pin</code>. Ask the owner
        for the pin.
      </p>
      <h3 id="err-pin-changed">WARNING: the fingerprint ... changed since your last login</h3>
      <p>
        The server&apos;s enrollment certificate is not the one <code>asp</code> saw before. Either the server was
        reinstalled, or someone is in the way, and <code>asp</code> did not sign in. If you are sure it is the same server,
        get the new pin from the owner, remove that address&apos;s line from <code>known_enroll.json</code>, and run{" "}
        <code>asp login --pin</code> again.
      </p>
      <h3 id="err-not-set-up">sign-in with github is not set up on this server</h3>
      <p>
        The owner has not run <code>asp configure</code> for that provider, or the secret is missing. Check with{" "}
        <code>asp configure web</code>.
      </p>
      <h3 id="err-not-allowed">you are not allowed on this server</h3>
      <p>
        No allow rule matches you, or you refused the request in the browser. Check the rules with{" "}
        <code>asp allow web --list</code>. For a <code>github-org:</code> rule, the person must be an active member of the
        organization (and the team, if one is named), and the organization must let your OAuth app read that membership.
        For a <code>google:@</code> rule, the account must be a verified Google Workspace account on that domain.
      </p>
      <h3 id="err-removed">your access was removed / your access has ended</h3>
      <p>
        The person was revoked, or their time ran out. An admin can let them back with <code>asp unban</code> or a new
        invite.
      </p>
      <h3 id="err-timeout">timed out: the code expired before you approved it</h3>
      <p>The browser step was not finished in time. Run <code>asp login</code> again for a new code.</p>
      <h3 id="err-too-many">too many sign-ins in progress</h3>
      <p>
        The server allows five unfinished sign-ins per address, and 50 in all. Wait a few minutes for old ones to expire.
      </p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>
          Manage the people who signed in: <a href="/docs/members">Members and roles</a>.
        </li>
        <li>
          All flags in one place: <a href="/docs/reference/asp">asp commands</a>.
        </li>
      </ul>
    </DocPage>
  );
}
