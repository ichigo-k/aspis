import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs } from "../parts";

export const metadata: Metadata = {
  title: "Saved servers",
  description: "Save, list, remove and connect to servers with asp add, ls, rm and connect, and how asp writes your SSH config.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/servers"
      title="Saved servers"
      lead="Give a server a short name once, then use that name everywhere: asp web, asp new web work, asp push file web:path. asp keeps the names in its own SSH config file, so plain ssh uses them too."
    >
      <Prereqs>
        <li>
          <code>asp</code> installed. See <a href="/docs/getting-started/install">Install</a>.
        </li>
        <li>OpenSSH on your laptop. <code>asp connect</code> runs <code>ssh</code>.</li>
      </Prereqs>

      <h2 id="add">Save a server</h2>
      <Code>{`asp add web you@203.0.113.10`}</Code>
      <Code lang="text">{`saved web (you@203.0.113.10). Connect with: asp web`}</Code>
      <p>
        The first argument is the name. The second is <code>user@host</code>. The host can be a name or an IP address. You can
        leave out <code>user@</code>, and <code>ssh</code> then uses your local user name.
      </p>
      <p>
        <code>asp add</code> does not contact the server. It only writes the entry. Connect once to check the login.
      </p>

      <h3 id="port">Use another SSH port</h3>
      <p>Add <code>-p</code> (or <code>--port</code>) with the port number. The flag can go before or after the other arguments:</p>
      <Code>{`asp add db admin@db.example.com -p 2222`}</Code>
      <Code lang="text">{`saved db (admin@db.example.com:2222). Connect with: asp db`}</Code>
      <Options
        rows={[
          ["-p, --port <port>", "SSH port on the server, 1 to 65535. Leave it out for the default, 22."],
        ]}
      />

      <h3 id="name-rules">Name rules</h3>
      <ul>
        <li>Letters, digits, <code>.</code>, <code>_</code> and <code>-</code>, up to 64 characters.</li>
        <li>It must start with a letter or digit.</li>
        <li>It must be new. To change a server, remove it and add it again.</li>
        <li>
          It cannot be an <code>asp</code> command word, such as <code>new</code>, <code>ls</code> or <code>help</code>. Since{" "}
          <code>asp &lt;name&gt;</code> connects, a server called <code>new</code> could never be reached that way.
        </li>
        <li>
          Also avoid other command names, such as <code>share</code>, <code>join</code> or <code>update</code>.{" "}
          <code>asp add</code> does not refuse them yet, but <code>asp share</code> would run the command, not connect.
        </li>
      </ul>
      <p>
        User and host are checked too: no spaces, no line breaks, and no leading <code>-</code>. The values go into an SSH config
        file, so <code>asp</code> refuses anything that <code>ssh</code> could read as an option.
      </p>

      <h2 id="ls">List saved servers</h2>
      <Code>{`asp ls`}</Code>
      <Code lang="text">{`NAME  TARGET
db    admin@db.example.com:2222
web   you@203.0.113.10`}</Code>
      <p>
        Servers are sorted by name. With none saved, <code>asp ls</code> prints{" "}
        <code>no servers yet. Add one with: asp add &lt;name&gt; &lt;user@host&gt;</code>.
      </p>
      <p>
        <code>asp ls</code> only shows servers saved with <code>asp add</code>. Hosts you wrote by hand in{" "}
        <code>~/.ssh/config</code> are not listed.
      </p>

      <h2 id="connect">Connect</h2>
      <p>Both lines do the same thing:</p>
      <Code>{`asp web
asp connect web`}</Code>
      <p>
        <code>asp</code> checks that <code>web</code> is saved, then runs <code>ssh web</code> in your terminal. Your keys, agent
        and the rest of your <code>~/.ssh/config</code> apply as usual. When <code>ssh</code> exits, <code>asp</code> exits with
        the same code.
      </p>
      <p>
        This is a plain SSH login, not a session. If the connection drops, the shell ends. For a shell that survives, use{" "}
        <code>asp new web work</code>. See <a href="/docs/sessions">Sessions</a>.
      </p>

      <h2 id="rm">Remove a server</h2>
      <Code>{`asp rm db`}</Code>
      <Code lang="text">{`removed db`}</Code>
      <p>
        This deletes the entry from <code>~/.ssh/aspis_config</code>. It does not touch the server, your keys, or your own{" "}
        <code>~/.ssh/config</code>.
      </p>

      <h2 id="ssh-config">How asp writes your SSH config</h2>
      <p>
        <code>asp</code> never rewrites your own entries. It keeps saved servers in a separate file,{" "}
        <code>~/.ssh/aspis_config</code> (mode <code>0600</code>):
      </p>
      <Code lang="text" title="~/.ssh/aspis_config">{`# Managed by asp. Change it with \`asp add\` and \`asp rm\`.

Host db
    HostName db.example.com
    User admin
    Port 2222

Host web
    HostName 203.0.113.10
    User you`}</Code>
      <p>
        The first time you run <code>asp add</code>, it adds one line to the top of <code>~/.ssh/config</code>, followed by a
        blank line:
      </p>
      <Code lang="text" title="~/.ssh/config">{`Include aspis_config`}</Code>
      <p>
        The line goes at the top because an <code>Include</code> after a <code>Host</code> or <code>Match</code> line would only
        apply to that block. Before it changes the file the first time, <code>asp</code> copies the original to{" "}
        <code>~/.ssh/config.aspis.bak</code>. If the <code>Include</code> line is already there, the file is left alone. Both
        files are written to a temporary file first and then renamed, so a crash cannot leave half a file.
      </p>
      <p>
        Because of the <code>Include</code>, plain <code>ssh web</code>, <code>scp</code> and editors with SSH support all know
        your saved names, with or without <code>asp</code>.
      </p>
      <Callout type="warning">
        <p>
          Do not edit <code>aspis_config</code> by hand. <code>asp</code> rewrites the whole file on every <code>add</code> and{" "}
          <code>rm</code>, and it only keeps <code>HostName</code>, <code>User</code> and <code>Port</code>. Put other options in
          your own <code>~/.ssh/config</code> under a <code>Host web</code> block.
        </p>
      </Callout>
      <p>
        <code>asp rm</code> leaves the <code>Include</code> line in place. To undo everything, delete{" "}
        <code>~/.ssh/aspis_config</code> and remove the <code>Include aspis_config</code> line from <code>~/.ssh/config</code>.
      </p>

      <h2 id="common-errors">Common errors</h2>
      <Options
        head={["Message", "What to do"]}
        rows={[
          [
            "server already exists: web (run `asp rm web` first)",
            "The name is taken. Pick another, or remove the old entry first.",
          ],
          [
            "\"new\" is an asp command, pick another name",
            "The name is an asp command word. Pick another.",
          ],
          [
            "bad server name \"my server\" (use letters, digits, . _ -; max 64)",
            "Use only the characters in the name rules above.",
          ],
          ["bad user name \"...\"", "The part before @ has a character that is not allowed."],
          ["bad host \"...\"", "The host is empty, has a space, or starts with -."],
          ["bad port 70000", "Use a port from 1 to 65535."],
          [
            "no such server: web (see `asp ls`, add with `asp add`)",
            <>The name is not saved. Hosts only in your own <code>~/.ssh/config</code> do not count. Use <code>ssh</code> for those, or save them with <code>asp add</code>.</>,
          ],
          [
            "cannot run ssh (is OpenSSH installed?)",
            <>Install the OpenSSH client and make sure <code>ssh</code> is on your <code>PATH</code>.</>,
          ],
        ]}
      />
      <p>
        Every error starts with <code>asp: </code>. Wrong arguments print the command&apos;s usage line, for example{" "}
        <code>usage: asp add &lt;name&gt; &lt;user@host&gt; [-p port]</code>.
      </p>

      <h2 id="related">Related</h2>
      <ul>
        <li><a href="/docs/sessions">Sessions</a>: shells that survive a dropped connection.</li>
        <li><a href="/docs/keys">Keys and passkeys</a>: make an SSH key to log in with.</li>
        <li><a href="/docs/reference/asp">asp commands</a>: every command and flag.</li>
      </ul>
    </DocPage>
  );
}
