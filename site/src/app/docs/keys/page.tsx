import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "Keys and passkeys",
  description: "List your SSH keys and make a new one, or a FIDO2 passkey on a hardware security key, with asp keys.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/keys"
      title="Keys and passkeys"
      lead="asp keys lists the SSH keys in ~/.ssh and makes new ones. With --passkey the private key lives on a hardware security key, and every login needs a touch."
    >
      <Prereqs>
        <li>
          <code>asp</code> installed. See <a href="/docs/getting-started/install">Install</a>.
        </li>
        <li>
          <code>ssh-keygen</code> on your <code>PATH</code>. It comes with OpenSSH. <code>asp</code> runs it for every key
          operation and never reads or writes private key material itself.
        </li>
        <li>For a passkey: a FIDO2 security key, and OpenSSH with security key support on your laptop and the server.</li>
      </Prereqs>

      <h2 id="list">List your keys</h2>
      <Code>{`asp keys`}</Code>
      <p>
        For every <code>.pub</code> file in <code>~/.ssh</code>, <code>asp</code> runs <code>ssh-keygen -l -f &lt;file&gt;</code>.
        Each line shows the key size, its SHA-256 fingerprint, its comment and its type, as <code>ssh-keygen</code> prints them.
      </p>
      <p>With no public keys in <code>~/.ssh</code>, it prints:</p>
      <Code lang="text">{`no keys yet. Create one with: asp keys new [--passkey]`}</Code>

      <h2 id="new">Make a new key</h2>
      <Code>{`asp keys new`}</Code>
      <p>
        This runs <code>ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519</code>. <code>ssh-keygen</code> asks for a passphrase in your
        terminal. You get two files: <code>id_ed25519</code> (private) and <code>id_ed25519.pub</code> (public).
      </p>
      <p>
        If <code>~/.ssh</code> does not exist, <code>asp</code> creates it with mode <code>0700</code>. If either file already
        exists, <code>asp</code> stops before running <code>ssh-keygen</code>, so an existing key is never overwritten.
      </p>

      <h3 id="name">Pick a file name</h3>
      <p>Use <code>--name</code> to write the key under another name in <code>~/.ssh</code>:</p>
      <Code>{`asp keys new --name id_work`}</Code>
      <p>
        The name may use letters, digits, <code>.</code>, <code>_</code> and <code>-</code>, up to 64 characters, and must start
        with a letter or digit. It is a file name inside <code>~/.ssh</code>, not a path.
      </p>

      <h2 id="passkey">Make a passkey</h2>
      <p>A passkey keeps the private key on a hardware security key. The file on disk is only a handle to it.</p>
      <Steps>
        <Step title="Plug in the security key">
          <p>Insert it before you run the command.</p>
        </Step>
        <Step title="Make the key">
          <Code>{`asp keys new --passkey`}</Code>
          <Code lang="text">{`Insert your security key. Touch it when it blinks.`}</Code>
          <p>
            This runs <code>ssh-keygen -t ed25519-sk -f ~/.ssh/id_ed25519_sk</code>. Touch the key when it blinks. Your key may
            also ask for its PIN.
          </p>
        </Step>
        <Step title="Set a passphrase">
          <p><code>ssh-keygen</code> asks for a passphrase for the handle file. You can leave it empty.</p>
        </Step>
      </Steps>
      <p>
        You get <code>id_ed25519_sk</code> and <code>id_ed25519_sk.pub</code>. Every login with this key needs the security key
        plugged in and a touch.
      </p>
      <Callout type="note">
        <p>
          The server must accept <code>sk-ssh-ed25519@openssh.com</code> keys. Older OpenSSH servers do not. If the login is
          refused, check the OpenSSH version on the server.
        </p>
      </Callout>

      <h2 id="options">Options</h2>
      <Options
        rows={[
          ["--passkey", <>Make a FIDO2 key (<code>ed25519-sk</code>) on a hardware security key. Default file: <code>id_ed25519_sk</code>.</>],
          ["--name <file>", <>File name inside <code>~/.ssh</code>. Default: <code>id_ed25519</code>, or <code>id_ed25519_sk</code> with <code>--passkey</code>.</>],
        ]}
      />

      <h2 id="use-the-key">Use the new key on a server</h2>
      <p>
        <code>asp keys new</code> only makes the key on your laptop. It does not copy it anywhere. To log in with it, add the
        contents of the <code>.pub</code> file to <code>~/.ssh/authorized_keys</code> on the server, the same as with any SSH
        key.
      </p>
      <p>
        If you used <code>--name</code>, <code>ssh</code> does not try that file by default. Point to it with an{" "}
        <code>IdentityFile</code> line in your own <code>~/.ssh/config</code>, under a <code>Host</code> block for that server.
      </p>

      <h2 id="common-errors">Common errors</h2>
      <h3 id="err-exists">already exists</h3>
      <Code lang="text">{`asp: /home/you/.ssh/id_ed25519 already exists; pick another with --name`}</Code>
      <p>You already have a key with that name. Choose a new one with <code>--name</code>. Nothing was changed.</p>
      <h3 id="err-bad-name">bad key file name</h3>
      <Code lang="text">{`asp: bad key file name "../id" (use letters, digits, . _ -)`}</Code>
      <p>The name has a character that is not allowed, such as <code>/</code>. Use a plain file name.</p>
      <h3 id="err-usage">usage</h3>
      <Code lang="text">{`usage: asp keys [new [--passkey]]`}</Code>
      <p>
        <code>asp keys</code> takes no other arguments. Use <code>asp keys</code> to list and <code>asp keys new</code> to make a
        key.
      </p>
      <h3 id="err-ssh-keygen">cannot run ssh-keygen</h3>
      <p>
        <code>asp</code> could not start <code>ssh-keygen</code>. Install the OpenSSH client. If <code>ssh-keygen</code> itself
        fails, for example when no security key is found, its own message is shown and <code>asp</code> exits with its code.
      </p>

      <h2 id="related">Related</h2>
      <ul>
        <li><a href="/docs/servers">Saved servers</a>: save a server and connect with your key.</li>
        <li><a href="/docs/sso">Sign in with GitHub or Google</a>: short-lived certificates instead of copying keys around.</li>
        <li><a href="/docs/reference/asp">asp commands</a>: every command and flag.</li>
      </ul>
    </DocPage>
  );
}
