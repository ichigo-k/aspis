import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Planned } from "../../parts";

export const metadata: Metadata = {
  title: "asp commands",
  description: "Every asp command with its usage line, flags, and a link to the guide.",
};

type Cmd = {
  name: string;
  usage: string;
  summary: React.ReactNode;
  guide?: { href: string; title: string };
  flags?: [string, React.ReactNode][];
  planned?: boolean;
};

type Group = { id: string; title: string; intro?: React.ReactNode; cmds: Cmd[] };

const servers = { href: "/docs/servers", title: "Saved servers" };
const sessions = { href: "/docs/sessions", title: "Sessions" };
const files = { href: "/docs/files", title: "File transfer" };
const ports = { href: "/docs/port-forwarding", title: "Port forwarding" };
const keys = { href: "/docs/keys", title: "Keys and passkeys" };
const sharing = { href: "/docs/sharing", title: "Share a session" };
const members = { href: "/docs/members", title: "Members and roles" };
const sso = { href: "/docs/sso", title: "Sign in with GitHub or Google" };
const dash = { href: "/docs/dashboard", title: "Dashboard" };
const shield = { href: "/docs/shield", title: "Shield" };

const copyFlags: [string, React.ReactNode][] = [
  ["-q", "Quiet. No progress line."],
  ["-r", "Accepted for scp compatibility. Folders are always copied whole."],
  ["-p", "Keep times and modes. Only matters when asp falls back to scp; the aspd transfer always keeps modes."],
  ["--", "Ends the flags. Use it before a path that starts with -."],
];

const groups: Group[] = [
  {
    id: "servers",
    title: "Servers",
    cmds: [
      {
        name: "add",
        usage: "asp add <name> <user@host> [-p port]",
        summary: "Save a server under a short name. It is written to ~/.ssh/aspis_config, so plain ssh <name> works too.",
        guide: servers,
        flags: [
          ["-p N, --port N", "SSH port, if not 22."],
        ],
      },
      {
        name: "connect",
        usage: "asp connect <name>",
        summary: (
          <>
            Open a plain SSH shell on a saved server. <code>asp &lt;name&gt;</code> does the same.
          </>
        ),
        guide: servers,
      },
      { name: "ls", usage: "asp ls", summary: "List saved servers.", guide: servers },
      { name: "rm", usage: "asp rm <name>", summary: "Remove a saved server.", guide: servers },
      {
        name: "update",
        usage: "asp update",
        summary: "Print your version, check for a newer one, and show the command that upgrades asp.",
        guide: { href: "/docs/getting-started/install", title: "Install" },
      },
    ],
  },
  {
    id: "sessions",
    title: "Sessions",
    intro: (
      <p>
        These use <code>aspd</code> on the server when it is installed, and <code>tmux</code> when it is not. If the connection
        drops, <code>asp new</code> and <code>asp attach</code> reconnect on their own, up to 30 tries in a row.
      </p>
    ),
    cmds: [
      { name: "attach", usage: "asp attach <server> <session>", summary: "Attach to a running session.", guide: sessions },
      {
        name: "detach",
        usage: "asp detach",
        summary: (
          <>
            Print how to detach. It does not detach by itself: inside a session, press <code>Ctrl-b</code> then <code>d</code>.
          </>
        ),
        guide: sessions,
      },
      { name: "kill", usage: "asp kill <server> <session>", summary: "End a session and the programs in it.", guide: sessions },
      { name: "new", usage: "asp new <server> <session>", summary: "Start a session and attach to it.", guide: sessions },
      { name: "sessions", usage: "asp sessions <server>", summary: "List your sessions on a server.", guide: sessions },
    ],
  },
  {
    id: "files-and-ports",
    title: "Files and ports",
    intro: (
      <p>
        Copies to a saved server go through <code>aspd</code> and resume where they stopped. If <code>aspd</code> is not on the
        server, asp falls back to <code>scp</code>, which does not resume.
      </p>
    ),
    cmds: [
      {
        name: "cp",
        usage: "asp cp [-r] [-p] [-q] <src>... <dst>",
        summary: "Copy files with scp syntax. Copies that are not between your laptop and one saved server are handed to scp.",
        guide: files,
        flags: copyFlags,
      },
      {
        name: "fwd",
        usage: "asp fwd <server> [<local>:]<port> [--remote-host <host>]",
        summary: "Forward a local port to a port on or near the server. Reconnects if the connection drops. Ctrl-C stops it.",
        guide: ports,
        flags: [
          ["<port>", "Use the same port number on both ends."],
          ["<local>:<port>", "Listen on <local> on your laptop, connect to <port> on the far side."],
          ["--remote-host <host>", "Host to reach from the server. Default localhost (the server itself)."],
        ],
      },
      {
        name: "pull",
        usage: "asp pull [-q] <server>:<path>... <local>",
        summary: "Download files from a saved server.",
        guide: files,
        flags: copyFlags,
      },
      {
        name: "push",
        usage: "asp push [-q] <local>... <server>:<path>",
        summary: "Upload files to a saved server.",
        guide: files,
        flags: copyFlags,
      },
    ],
  },
  {
    id: "keys",
    title: "Keys",
    cmds: [
      {
        name: "keys",
        usage: "asp keys [new [--passkey]]",
        summary: (
          <>
            With no arguments, list the public keys in <code>~/.ssh</code>. <code>asp keys new</code> makes a new key with{" "}
            <code>ssh-keygen</code>, which asks for the passphrase.
          </>
        ),
        guide: keys,
        flags: [
          ["--passkey", "Make an ed25519-sk key on a FIDO2 security key. Default file id_ed25519_sk."],
          ["--name <file>", "File name inside ~/.ssh. Default id_ed25519 (or id_ed25519_sk with --passkey)."],
        ],
      },
    ],
  },
  {
    id: "shared-sessions",
    title: "Shared sessions",
    cmds: [
      {
        name: "join",
        usage: "asp join <host> <session> --code <code> [--as <name>] [--enroll-port N] [-p <ssh port>]",
        summary: "Join someone else's shared session with the code they sent you. Needs no account on the server.",
        guide: sharing,
        flags: [
          ["--code <code>", "Required. The whole code, CODE.FINGERPRINT."],
          ["--as <name>", "Your name in the session. Default is your user name on this machine."],
          ["--enroll-port N", "The server's enrollment port. Default 7443."],
          ["-p N", "The server's SSH port. Default 22."],
        ],
      },
      {
        name: "kick",
        usage: "asp kick <server> <session> <guest>",
        summary: "Remove a guest from a session at once.",
        guide: sharing,
      },
      {
        name: "share",
        usage: "asp share <server> <session> [--read-only] [--minutes N]",
        summary: "Make a one-time invite code for a session, and print the asp join line to send.",
        guide: sharing,
        flags: [
          ["--read-only", "The guest can watch but not type."],
          ["--minutes N", "How long the code is valid, 1 to 1440. Default 30."],
        ],
      },
      {
        name: "unshare",
        usage: "asp unshare <server> <session>",
        summary: "Stop sharing and remove every guest.",
        guide: sharing,
      },
      { name: "who", usage: "asp who <server> <session>", summary: "Show the guests in a session.", guide: sharing },
    ],
  },
  {
    id: "server-access",
    title: "Server access",
    cmds: [
      {
        name: "accept",
        usage: "asp accept <code>@<host>[:enrollport] [--enroll-port N]",
        summary: "Accept an invite. asp sends your public key, saves the server, and prints how to connect.",
        guide: members,
        flags: [["--enroll-port N", "The server's enrollment port, if not 7443. You can also write it as @host:port."]],
      },
      {
        name: "allow",
        usage: "asp allow <server> <rule> [--role user|admin] | --list | --remove <rule>",
        summary: "Say who may sign in with GitHub or Google.",
        guide: sso,
        flags: [
          ["<rule>", "github:<user>, github-org:<org>[/<team>] or google:@<domain>."],
          ["--role user|admin", "Role for people this rule lets in. Default user."],
          ["--list", "List the rules."],
          ["--remove <rule>", "Remove a rule."],
        ],
      },
      {
        name: "configure",
        usage: "asp configure <server> [github|google] [--client-id X] [--secret-stdin]",
        summary: "Set up GitHub or Google sign-in with your own OAuth app. With no provider, show which ones are set up.",
        guide: sso,
        flags: [
          ["--client-id X", "The OAuth app's client ID. asp asks for it if you leave it out."],
          ["--secret-stdin", "Read the client secret from standard input. Otherwise asp asks for it with the input hidden."],
        ],
      },
      {
        name: "invite",
        usage: "asp invite <server> <github:user|email> [--role user|admin] [--for 7d]",
        summary: "Invite a person. github:<user> adds them at once with their GitHub keys. An email address gets a one-time code that works for 48 hours.",
        guide: members,
        flags: [
          ["--role user|admin", "Their role. Default user."],
          ["--for <time>", "How long their access lasts, like 7d, 12h or 90m. Default: no end."],
        ],
      },
      {
        name: "login",
        usage: "asp login <host> [--provider github|google] [--pin <PIN>] [--enroll-port N] [-p <ssh port>]",
        summary: "Sign in with GitHub or Google and open a shell with a short-lived certificate.",
        guide: sso,
        flags: [
          ["--provider github|google", "Default github."],
          ["--pin <PIN>", "The server's fingerprint. Needed the first time; asp remembers it after that."],
          ["--enroll-port N", "The server's enrollment port. Default 7443."],
          ["-p N", "The server's SSH port. Default 22."],
        ],
      },
      { name: "members", usage: "asp members <server>", summary: "List members, their role, where they came from, and when access ends.", guide: members },
      { name: "revoke", usage: "asp revoke <server> <member>", summary: "Remove a member's access.", guide: members },
      { name: "role", usage: "asp role <server> <member> user|admin", summary: "Change a member's role.", guide: members },
      {
        name: "unban",
        usage: "asp unban <server> <identity>",
        summary: "Let a revoked or expired person sign in again. The allow list still decides.",
        guide: members,
      },
    ],
  },
  {
    id: "dashboard",
    title: "Dashboard",
    cmds: [
      {
        name: "dash",
        usage: "asp dash <server> [--port N] [--no-open]",
        summary: "Open the server's web dashboard in your browser through an SSH tunnel. Ctrl-C closes it. Admins only.",
        guide: dash,
        flags: [
          ["--port N", "Local port, 1024 to 65535. Default: the server's dashboard port if it is free here, or any free port."],
          ["--no-open", "Print the one-time link instead of opening the browser."],
        ],
      },
    ],
  },
  {
    id: "shield",
    title: "Shield",
    intro: (
      <p>
        These commands are listed in <code>asp help</code> but are not built yet. Each one stops with{" "}
        <code>asp: not implemented yet</code>. See <a href="/docs/shield">Shield</a> for what works today.
      </p>
    ),
    cmds: [
      { name: "allow-ip", usage: "asp allow-ip <server> <ip|cidr>", summary: "Allow an address.", guide: shield, planned: true },
      { name: "audit", usage: "asp audit <server> [--fix]", summary: "Check server security.", guide: shield, planned: true },
      { name: "block", usage: "asp block <server> <ip|cidr> [--for 24h]", summary: "Block an address.", guide: shield, planned: true },
      { name: "blocked", usage: "asp blocked <server>", summary: "List blocked addresses.", guide: shield, planned: true },
      { name: "unblock", usage: "asp unblock <server> <ip>", summary: "Unblock an address.", guide: shield, planned: true },
    ],
  },
];

export default function Page() {
  return (
    <DocPage
      href="/docs/reference/asp"
      title="asp commands"
      lead="Every asp command, grouped the way asp help groups them. Each entry has the usage line, what it does, its flags, and a link to the guide."
    >
      <h2 id="general">General</h2>
      <Code>{`asp <server>
asp <command> [args]
asp help
asp version`}</Code>
      <ul>
        <li>
          <code>asp &lt;server&gt;</code> connects to a saved server. Any first word that is not a command is taken as a
          server name.
        </li>
        <li>
          <code>asp help</code>, <code>asp -h</code>, <code>asp --help</code> and <code>asp</code> on its own print the
          command list.
        </li>
        <li><code>asp version</code> and <code>asp --version</code> print the version.</li>
        <li>Flags can go before or after the other arguments.</li>
        <li>
          After a command, in a terminal, asp may print one line on standard error when a newer version is out. Set{" "}
          <code>ASPIS_NO_UPDATE_CHECK=1</code> to turn this off.
        </li>
      </ul>

      <h3 id="exit-codes">Exit codes</h3>
      <Options
        head={["Code", "Meaning"]}
        rows={[
          ["0", "The command worked."],
          ["1", <>An error. asp prints <code>asp: &lt;message&gt;</code> on standard error.</>],
          [
            "2",
            <>
              Wrong arguments. asp prints <code>usage: asp &lt;command&gt; ...</code>. An unknown option as the first word, like{" "}
              <code>asp --foo</code>, also exits 2.
            </>,
          ],
          ["other", <>When asp runs <code>ssh</code> or <code>scp</code> and that program fails, asp exits with its code.</>],
        ]}
      />

      {groups.map((g) => (
        <section key={g.id}>
          <h2 id={g.id}>{g.title}</h2>
          {g.intro}
          {g.cmds.map((c) => (
            <div key={c.name}>
              <h3 id={`cmd-${c.name}`}>{c.name}</h3>
              <p>
                <code>{c.usage}</code>
                {c.planned && <Planned />}
              </p>
              <p>{c.summary}</p>
              {c.flags && <Options rows={c.flags} />}
              {c.guide && (
                <p>
                  Guide: <a href={c.guide.href}>{c.guide.title}</a>
                </p>
              )}
            </div>
          ))}
        </section>
      ))}

      <Callout type="note">
        <p>
          <code>asp help</code> sorts its sections by an internal key, so it prints Files and ports, Keys, Servers and Sessions
          in that order. The commands are the same as on this page.
        </p>
      </Callout>
    </DocPage>
  );
}
