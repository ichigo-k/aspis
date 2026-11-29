import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Dashboard",
  description: "Open aspd's web dashboard through an SSH tunnel to see sessions, members, alerts and the activity log.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/dashboard"
      title="Dashboard"
      lead="aspd serves a web dashboard on the server's localhost only. asp dash opens an SSH tunnel to it and signs you in with a one-time link. From there you can see who is on the server, end sessions, manage members and read the activity log."
    >
      <Prereqs>
        <li>
          <code>asp</code> on your laptop and a saved server. See <a href="/docs/servers">Saved servers</a>.
        </li>
        <li>
          <code>aspd</code> installed and running on the server. See{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </li>
        <li>
          You are a server owner or have the <code>admin</code> role. See <a href="/docs/members">Members and roles</a>.
        </li>
        <li>A browser with internet access. The dashboard loads its styles, scripts and fonts from public CDNs.</li>
      </Prereqs>

      <h2 id="open">Open the dashboard</h2>
      <Steps>
        <Step title="Run asp dash">
          <Code>asp dash web</Code>
          <p>asp asks the server for a login link, opens the tunnel and opens your browser:</p>
          <Code lang="text">Dashboard open in your browser (http://127.0.0.1:7480). Ctrl-C closes it.</Code>
        </Step>
        <Step title="Use it">
          <p>
            The browser goes to <code>http://127.0.0.1:&lt;port&gt;/login</code> with a one-time token, is signed in, and is
            sent on to the Overview page. The token is removed from the address bar.
          </p>
        </Step>
        <Step title="Close it">
          <p>
            Press <strong>Ctrl-C</strong> in the terminal. The tunnel closes and the page stops working. Run{" "}
            <code>asp dash web</code> again to open a new one.
          </p>
        </Step>
      </Steps>

      <h3 id="options">Options</h3>
      <Options
        rows={[
          [
            "--port N",
            "The port to use on your laptop, from 1024 to 65535. Without it, asp uses the server's dashboard port (7480 unless changed) if it is free on your laptop, and any free port if not.",
          ],
          ["--no-open", "Do not open a browser. asp prints the link instead."],
        ]}
      />
      <p>With <code>--no-open</code>, or when asp cannot start your browser, you see:</p>
      <Code lang="text">{`Open this link within two minutes (it works once):
  http://127.0.0.1:7480/login?t=<token>
Ctrl-C closes the dashboard.`}</Code>
      <p>
        If the tunnel drops while the dashboard is open, asp reconnects it in the same way as{" "}
        <a href="/docs/port-forwarding#reconnect">asp fwd</a>.
      </p>

      <h2 id="how-it-works">How you get in</h2>
      <ol>
        <li>
          <code>asp dash</code> runs <code>aspd rpc</code> over SSH and asks for a login token. The server checks your role
          first, as it does for every other command.
        </li>
        <li>
          asp forwards a port on your laptop to <code>127.0.0.1:7480</code> on the server, the same way{" "}
          <code>asp fwd</code> does.
        </li>
        <li>
          The browser opens <code>/login?t=&lt;token&gt;</code>. The token works once and only for two minutes. The server
          swaps it for a session cookie that lasts 12 hours and can only be used through the tunnel.
        </li>
        <li>
          Every button in the dashboard runs the same permission checks as the command line, as the person who ran{" "}
          <code>asp dash</code>. What you do is written to the activity log under your name.
        </li>
      </ol>

      <h2 id="who-may-open">Who may open it</h2>
      <p>
        Server owners and members with the <code>admin</code> role. Members with the <code>user</code> role are refused:
      </p>
      <Code lang="text">asp: forbidden: the dashboard is for admins</Code>
      <p>
        The role is checked again on every request. If an admin is demoted or removed, the dashboard stops working for them
        at their next click.
      </p>
      <p>
        An admin can end or change other people&apos;s sessions, but not a server owner&apos;s. Only a server owner can change
        an owner&apos;s sessions.
      </p>
      <Callout type="note">
        <p>
          If you log in with a short-lived certificate from <code>asp login</code>, that certificate does not allow port
          forwarding, so the tunnel cannot start. Logins with your own SSH key are not affected.
        </p>
      </Callout>

      <h2 id="pages">Pages</h2>
      <Options
        head={["Page", "What it shows and does"]}
        rows={[
          [
            "Overview",
            "Server name, OS, uptime and aspd version. People connected now, members and waiting invites, refused sign-ins in the last 24 hours, addresses blocked now. CPU, memory and disk (Linux servers only). A 48-hour chart of refused sign-ins, the top sources, recent alerts and recent guest commands.",
          ],
          ["Alerts", "New admins, new joiners, sign-ins from new places and blocked addresses."],
          ["Sessions", "Every session kept by aspd on the server, for every account. End a session."],
          ["Shared sessions", "Sessions with guests in them right now. Remove one guest, or stop sharing to remove them all."],
          ["Members", "People with their own account. Change a role, remove a member, invite someone, cancel an invite, unban a removed person."],
          ["Keys & certificates", "Login keys aspd manages, and short-lived certificates it signed in the last 24 hours."],
          ["Blocked IPs", "Block or unblock an address at aspd's sign-up port."],
          ["Activity log", "Who did what, newest first. Filter by sign-ins, guest commands, sharing, members or Shield."],
          ["Settings", "GitHub or Google sign-in, who may sign in, Shield limits, and turning the sign-up port on or off."],
        ]}
      />
      <Callout type="note">
        <p>
          Blocked IPs on this page are refused at aspd&apos;s sign-up port only. They are not blocked from SSH itself. Email
          setup is not available yet, so alerts are kept in the activity log and on the Alerts page.
        </p>
      </Callout>
      <p>
        The Sessions pages list sessions kept by <code>aspd</code>. Sessions that asp started with tmux, on a server
        without <code>aspd</code>, do not appear. See <a href="/docs/sessions#on-the-server">Sessions</a>.
      </p>

      <h2 id="safety">What is exposed</h2>
      <ul>
        <li>
          aspd listens on <code>127.0.0.1</code> only and refuses to start the dashboard on any other address. Nothing is
          open to the internet.
        </li>
        <li>
          Requests whose host name is not <code>localhost</code> or a loopback address are refused with{" "}
          <code>this dashboard only answers on localhost</code>.
        </li>
        <li>Changes need a POST from the dashboard&apos;s own page with a per-session token.</li>
        <li>On your laptop, the tunnel listens on <code>127.0.0.1</code> only.</li>
      </ul>

      <h2 id="configure">Change the port or turn it off</h2>
      <p>
        The dashboard reads <code>dash.json</code> in aspd&apos;s state folder (<code>/var/lib/aspd</code> by default) when
        aspd starts. Both fields are optional:
      </p>
      <Code lang="text" title="/var/lib/aspd/dash.json">{`{
  "port": 7480,
  "disabled": false
}`}</Code>
      <p>
        Set <code>&quot;disabled&quot;: true</code> to turn the dashboard off. Restart aspd after you change the file.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <Options
        head={["Message", "What to do"]}
        rows={[
          ["forbidden: the dashboard is for admins", "Your account has the user role. Ask an owner or admin to change it, or to open the dashboard."],
          ["aspd is not installed on <server>", "Install aspd on the server. See Set up a server."],
          ["aspd is not running (cannot reach ...)", "Start the aspd service on the server."],
          ["local port N is not free", "Something on your laptop uses that port. Pick another with --port, or leave --port out."],
          ["the tunnel did not come up; see the ssh message above", "ssh could not open the tunnel within 20 seconds. Read the ssh error printed before this line."],
          ["too many dashboard links waiting; try again in two minutes", "More than 20 unused links are waiting. They end after two minutes."],
        ]}
      />
      <h3 id="link-ended">The browser says &quot;This link has ended&quot;</h3>
      <p>
        Dashboard links work once and only for two minutes. The page also shows when your 12-hour session has ended. Run{" "}
        <code>asp dash web</code> again for a new link.
      </p>

      <h2 id="related">Related</h2>
      <ul>
        <li>
          <a href="/docs/members">Members and roles</a>: who is an admin.
        </li>
        <li>
          <a href="/docs/sharing">Share a session</a>: what guests can do.
        </li>
        <li>
          <a href="/docs/shield">Shield</a>: blocking addresses.
        </li>
        <li>
          <a href="/docs/reference/aspd">aspd commands</a>.
        </li>
      </ul>
    </DocPage>
  );
}
