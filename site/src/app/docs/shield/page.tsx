import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Planned } from "../parts";

export const metadata: Metadata = {
  title: "Shield",
  description: "What Shield does today: it blocks addresses that keep failing at aspd's sign-up port. Firewall blocking and the asp shield commands are planned.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/shield"
      title="Shield"
      lead="Shield is aspd's protection against people guessing codes. Today it watches one door, aspd's own sign-up port, and blocks addresses that fail there too often. Firewall blocking for SSH itself is planned, not built."
    >
      <Callout type="warning" title="What Shield does not do yet">
        <p>
          Shield does not read <code>sshd</code> logs, does not count failed SSH logins, and does not change the firewall.
          A blocked address can still reach <code>sshd</code> on port 22. If you need that today, use a tool built for it,
          such as your cloud provider&apos;s firewall or <code>fail2ban</code>.
        </p>
      </Callout>

      <h2 id="what-works-now">What works now</h2>
      <p>
        <code>aspd</code> runs a small HTTPS endpoint, the enrollment endpoint, on port <code>7443</code> by default. It is
        the one door open to people who have no login yet: guests who run <code>asp join</code>, invited people who run{" "}
        <code>asp accept</code>, and people who run <code>asp login</code>.
      </p>
      <p>Shield counts these failures, per address:</p>
      <ul>
        <li>a wrong or expired share code (<code>asp join</code>)</li>
        <li>a wrong or expired invite code (<code>asp accept</code>)</li>
        <li>a sign-in that is refused, or a bad sign-in handle (<code>asp login</code>)</li>
      </ul>
      <p>
        When one address fails too often, Shield blocks it at the enrollment endpoint for a while. A blocked address gets the
        error <code>blocked</code> on every request to that port until the block ends.
      </p>

      <h3 id="default-limits">Default limits</h3>
      <p>
        By default, 10 failures within 10 minutes block the address for 15 minutes. You can change these numbers in the
        dashboard (see <a href="#change-limits">Change the limits</a>).
      </p>

      <h3 id="how-addresses-are-grouped">How addresses are counted</h3>
      <ul>
        <li>An IPv4 address counts on its own.</li>
        <li>An IPv6 address counts as its whole <code>/64</code>, so moving to another address in the same block does not reset the count.</li>
        <li>Loopback addresses (this machine) are never counted or blocked.</li>
      </ul>

      <h3 id="separate-rate-limit">The separate rate limit</h3>
      <p>
        The enrollment endpoint also has a plain rate limit that is not part of Shield: 12 requests per address per minute
        (sign-in polling gets a larger budget). Going over it returns <code>too many requests; wait a minute</code>. It
        does not block the address.
      </p>

      <h2 id="use-the-dashboard">Block and unblock from the dashboard</h2>
      <p>
        The client commands for Shield are not built yet. For now you manage blocks in the dashboard. You need the{" "}
        <code>admin</code> role or owner rights on the server.
      </p>
      <Code>asp dash your-server</Code>
      <p>In the dashboard:</p>
      <ul>
        <li>
          <strong>Blocked IPs</strong> lists the addresses blocked right now, with the reason, who blocked them (an admin or
          Shield) and when the block ends. You can unblock an address from here.
        </li>
        <li>
          The same page has a form to block an address by hand for 1 hour, 1 day, 7 days or 30 days, with an optional reason.
        </li>
        <li>
          <strong>Overview</strong> shows refused sign-ins over the last 24 hours, the addresses they came from, and a{" "}
          <strong>Block</strong> button next to each. That button blocks the address for 24 hours.
        </li>
      </ul>
      <p>
        A manual block takes one IP address (an IPv6 address blocks its <code>/64</code>). It must be between 1 minute and
        365 days long. You cannot block a loopback address. Every block and unblock is written to the activity log.
      </p>
      <p>
        See <a href="/docs/dashboard">Dashboard</a> for how to open it.
      </p>

      <h2 id="change-limits">Change the limits</h2>
      <p>
        In the dashboard, open <strong>Settings</strong> and find <strong>Shield limits</strong>. Changing limits needs the{" "}
        <code>settings</code> permission, which admins and owners have.
      </p>
      <Options
        head={["Setting", "Allowed values"]}
        rows={[
          ["Refused tries", "3 to 1000 failures. Default 10."],
          ["Within (minutes)", "1 to 1440 minutes. Default 10."],
          ["Block for (minutes)", "1 to 525600 minutes (one year). Default 15."],
        ]}
      />
      <p>
        The limits are saved in <code>/var/lib/aspd/shield.json</code> and are read again when <code>aspd</code> starts.
      </p>

      <h2 id="limits-today">Limits to know about</h2>
      <ul>
        <li>
          <strong>Blocks live in memory.</strong> When <code>aspd</code> restarts, every block and every failure count is
          cleared. Only the limits are kept.
        </li>
        <li>
          <strong>One port only.</strong> A block applies to the enrollment endpoint. It does not affect <code>sshd</code>,
          the dashboard, or anything else on the server.
        </li>
        <li>
          <strong>No CIDR ranges.</strong> You block one address at a time (or one IPv6 <code>/64</code>).
        </li>
        <li>
          <strong>No admin exemption yet.</strong> The rule &quot;never block an admin&apos;s own address&quot; is wired in,
          but aspd does not track admins&apos; login addresses yet, so in practice no address is exempt except loopback.
        </li>
      </ul>

      <h2 id="alerts">Alerts when Shield blocks</h2>
      <p>
        When Shield blocks an address on its own, it writes an alert to the activity log, for example that the address
        &quot;was blocked at the enrollment endpoint until&quot; a given time. The alert shows on the dashboard&apos;s{" "}
        <strong>Alerts</strong> page. Email and webhook delivery are not built yet.
      </p>

      <h2 id="planned">Planned</h2>
      <p>
        The rest of Shield is on the plan but not built. These commands show in <code>asp help</code>, but today each one
        stops with <code>asp: not implemented yet</code>.
      </p>
      <div className="overflow-x-auto">
        <table>
          <thead>
            <tr>
              <th scope="col">Command</th>
              <th scope="col">What it will do</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td className="whitespace-nowrap"><code>{"asp block <server> <ip|cidr> [--for 24h]"}</code><Planned /></td>
              <td>Block an address or range.</td>
            </tr>
            <tr>
              <td className="whitespace-nowrap"><code>{"asp unblock <server> <ip>"}</code><Planned /></td>
              <td>Lift a block.</td>
            </tr>
            <tr>
              <td className="whitespace-nowrap"><code>{"asp blocked <server>"}</code><Planned /></td>
              <td>List blocked addresses with reason and expiry.</td>
            </tr>
            <tr>
              <td className="whitespace-nowrap"><code>{"asp allow-ip <server> <ip|cidr>"}</code><Planned /></td>
              <td>Allow an address. Part of an optional strict mode where only listed addresses may connect.</td>
            </tr>
            <tr>
              <td className="whitespace-nowrap"><code>{"asp audit <server> [--fix]"}</code><Planned /></td>
              <td>Check <code>sshd_config</code> and the server for weak settings, and offer safe fixes.</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p>Also planned for Shield:</p>
      <ul>
        <li>Reading failed SSH logins from the journal or <code>/var/log/auth.log</code>.</li>
        <li>Blocking at the system firewall (nftables, with iptables as a fallback), with longer blocks for repeat offenders.</li>
        <li>Never blocking addresses on the allow list or the address of an admin who is logged in.</li>
        <li>Alerts by email and webhook.</li>
      </ul>
    </DocPage>
  );
}
