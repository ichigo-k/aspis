import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Port forwarding",
  description: "Reach a database or admin page on your server from your laptop through SSH, without opening a port to the internet.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/port-forwarding"
      title="Port forwarding"
      lead="asp fwd makes a port on your server show up on your laptop. You can reach a database or an admin page that only listens on the server, without opening it to the internet. If the connection drops, asp brings the forward back."
    >
      <Prereqs>
        <li>
          <code>asp</code> on your laptop and a saved server. See <a href="/docs/servers">Saved servers</a>.
        </li>
        <li>A program on the server (or on a machine the server can reach) listening on the port you want.</li>
        <li>
          Nothing is needed on the server beyond <code>sshd</code>. <code>asp fwd</code> does not use <code>aspd</code>.
        </li>
      </Prereqs>

      <h2 id="usage">Usage</h2>
      <Code lang="text">asp fwd &lt;server&gt; [&lt;local&gt;:]&lt;port&gt; [--remote-host &lt;host&gt;]</Code>
      <Options
        head={["Argument", "What it means"]}
        rows={[
          ["<server>", "A saved server."],
          ["<port>", "The port to reach on the far side. With no <local>, the same number is used on your laptop."],
          ["<local>:<port>", "Use a different port on your laptop. 15432:5432 means localhost:15432 on your laptop reaches port 5432."],
          ["--remote-host <host>", "Where the server connects to. The default is localhost, which means the server itself. The name is looked up on the server."],
        ]}
      />
      <p>Ports must be between 1 and 65535.</p>

      <h2 id="database">Reach a database on the server</h2>
      <p>
        Say PostgreSQL runs on <code>web</code> and listens only on the server&apos;s own <code>localhost:5432</code>.
      </p>
      <Steps>
        <Step title="Start the forward">
          <Code>asp fwd web 5432</Code>
          <Code lang="text">forwarding localhost:5432 -&gt; web:5432 (Ctrl-C to stop)</Code>
          <p>Leave this terminal open. The forward lasts as long as the command runs.</p>
        </Step>
        <Step title="Connect from your laptop">
          <p>In another terminal, point your client at your own machine:</p>
          <Code>psql -h localhost -p 5432 -U app appdb</Code>
        </Step>
        <Step title="Stop the forward">
          <p>
            Go back to the first terminal and press <strong>Ctrl-C</strong>. The port on your laptop closes.
          </p>
        </Step>
      </Steps>

      <h3 id="port-in-use">If the port is already used on your laptop</h3>
      <p>
        If you run your own PostgreSQL on port 5432, asp stops before it connects:
      </p>
      <Code lang="text">asp: local port 5432 is not free: &lt;reason&gt;</Code>
      <p>Pick another local port:</p>
      <Code>asp fwd web 15432:5432</Code>
      <Code lang="text">forwarding localhost:15432 -&gt; web:5432 (Ctrl-C to stop)</Code>

      <h2 id="admin-page">Open an admin page</h2>
      <p>
        An admin page on the server&apos;s port 8080 works the same way. Forward it, then open{" "}
        <code>http://localhost:8080</code> in your browser:
      </p>
      <Code>asp fwd web 8080</Code>
      <p>
        On Linux and macOS, ports below 1024 on your laptop need root. To reach a page on the server&apos;s port 80, use a
        higher local port:
      </p>
      <Code>asp fwd web 8080:80</Code>

      <h2 id="remote-host">Reach another machine through the server</h2>
      <p>
        If the database is on a private machine that only the server can reach, give its name or address with{" "}
        <code>--remote-host</code>:
      </p>
      <Code>asp fwd web 5432 --remote-host db.internal</Code>
      <Code lang="text">forwarding localhost:5432 -&gt; db.internal:5432 via web (Ctrl-C to stop)</Code>
      <p>
        The server opens the connection to <code>db.internal:5432</code>, so the database sees it coming from the server.
        IPv4 and IPv6 addresses work too.
      </p>

      <h2 id="exposed">What is and is not exposed</h2>
      <ul>
        <li>
          On your laptop, the port listens on <code>localhost</code> only. Other machines on your Wi-Fi or office network
          cannot connect to it. Other accounts on the same laptop can.
        </li>
        <li>
          On the server, no new port is opened. The traffic travels inside your SSH connection, and{" "}
          <code>sshd</code> on the server makes the connection to the target for you.
        </li>
        <li>
          The target only needs to accept connections from the server. You do not have to open it in a firewall.
        </li>
      </ul>
      <Callout type="warning">
        <p>
          Anyone who can use your laptop while the forward runs can reach the service as if they were on the server. Stop the
          forward when you are done.
        </p>
      </Callout>

      <h2 id="reconnect">When the connection drops</h2>
      <p>asp runs ssh with keep-alive checks. If ssh loses the connection, asp starts it again:</p>
      <Code lang="text">{`asp: forward lost, reconnecting in 1s (try 1/30)
asp: forward lost, reconnecting in 2s (try 2/30)`}</Code>
      <p>
        The wait doubles after each try and stops growing at 15 seconds. If a forward stayed up for more than a minute
        before it dropped, the count and the wait start over. After 30 tries asp gives up with{" "}
        <code>connection lost; gave up after 30 tries</code>.
      </p>
      <p>
        Connections that were open through the forward when it dropped (for example a <code>psql</code> session) are closed.
        Connect them again once the forward is back.
      </p>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <h3 id="bad-port">bad port</h3>
      <p>
        <code>asp: bad port &quot;abc&quot;</code> means a port was not a number from 1 to 65535. Write{" "}
        <code>5432</code> or <code>15432:5432</code>.
      </p>
      <h3 id="forward-refused">The forward keeps failing right away</h3>
      <p>
        asp tells ssh to exit if it cannot set up the forward. Read the ssh message above the <code>forward lost</code>{" "}
        line: it says why. A common reason is a server whose <code>sshd</code> does not allow forwarding.
      </p>
      <Callout type="note">
        <p>
          If you log in with a short-lived certificate from <code>asp login</code> (see{" "}
          <a href="/docs/sso">Sign in with GitHub or Google</a>), that certificate does not allow port forwarding, so{" "}
          <code>asp fwd</code> will not work with it.
        </p>
      </Callout>
      <h3 id="connection-refused">The forward is up but the client cannot connect</h3>
      <p>
        Check that the program on the server is running and listening on that port. With the default{" "}
        <code>--remote-host localhost</code>, it must accept connections on the server&apos;s own <code>localhost</code>.
      </p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>
          Open the server&apos;s <a href="/docs/dashboard">Dashboard</a>, which uses the same kind of tunnel.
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
