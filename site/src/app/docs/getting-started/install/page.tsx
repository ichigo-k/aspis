import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Prereqs } from "../../parts";

export const metadata: Metadata = {
  title: "Install",
  description: "Install the asp client on macOS, Linux or Windows, and the aspd server helper on Linux.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/getting-started/install"
      title="Install"
      lead="Aspis ships as two programs from the same release: asp, the client for your laptop, and aspd, the helper for your Linux server. Install each one with a script, Homebrew, Scoop, or by hand."
    >
      <Prereqs>
        <li>
          For <code>asp</code>: macOS, Linux or Windows on amd64 or arm64, with OpenSSH installed (<code>ssh</code>,{" "}
          <code>scp</code> and <code>ssh-keygen</code>). <code>asp</code> runs these programs for you.
        </li>
        <li>
          For <code>aspd</code>: a Linux server on amd64 or arm64. See <a href="/docs/getting-started/server-setup">Set up a server</a>{" "}
          for the rest.
        </li>
        <li>
          For the macOS and Linux script: <code>curl</code>, <code>tar</code>, and <code>sha256sum</code> or <code>shasum</code>.
        </li>
      </Prereqs>

      <h2 id="which-program">Which program goes where</h2>
      <table>
        <thead>
          <tr>
            <th scope="col">Program</th>
            <th scope="col">Where it goes</th>
            <th scope="col">What it does</th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td><code>asp</code></td>
            <td>Your laptop</td>
            <td>Saves servers, starts and reattaches sessions, copies files, shares sessions.</td>
          </tr>
          <tr>
            <td><code>aspd</code></td>
            <td>Each Linux server</td>
            <td>Keeps sessions running, resumes file copies, signs short-lived certificates for guests and members.</td>
          </tr>
        </tbody>
      </table>
      <p>
        Plain <code>asp &lt;server&gt;</code> works without <code>aspd</code>. Most other features need <code>aspd</code> on the
        server.
      </p>

      <h2 id="script-unix">Install with the script on macOS or Linux</h2>
      <p>Install the client:</p>
      <Code>{`curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh`}</Code>
      <p>Install the server helper instead (run this on the server):</p>
      <Code>{`curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh -s -- --server`}</Code>
      <p>The script takes one option:</p>
      <Options
        rows={[
          ["--client", <>Install <code>asp</code> only. This is the default.</>],
          ["--server", <>Install <code>aspd</code> only.</>],
          ["--both", <>Install <code>asp</code> and <code>aspd</code>.</>],
          ["-h, --help", "Print the usage line and stop."],
        ]}
      />

      <h3 id="what-the-script-does">What the script does</h3>
      <ol>
        <li>Finds your system (Linux or macOS) and CPU (amd64 or arm64). Anything else stops the script.</li>
        <li>Looks up the newest release tag on GitHub.</li>
        <li>
          Downloads <code>checksums.txt</code> and the archive for your system, for example{" "}
          <code>asp_&lt;version&gt;_linux_amd64.tar.gz</code>.
        </li>
        <li>
          Checks the archive&apos;s SHA-256 against <code>checksums.txt</code>. If they differ, it stops and installs nothing.
        </li>
        <li>Unpacks the program and copies it into the install folder with mode <code>0755</code>.</li>
      </ol>
      <p>
        The script never runs <code>sudo</code>. It installs to <code>/usr/local/bin</code> if you can write there, and to{" "}
        <code>~/.local/bin</code> otherwise. When it is done it prints a line like this:
      </p>
      <Code lang="text">{`Installed asp 0.1.0 to /home/you/.local/bin/asp`}</Code>

      <h3 id="script-env">Settings for the script</h3>
      <Options
        head={["Variable", "What it does"]}
        rows={[
          ["ASPIS_VERSION", <>Install this release tag instead of the newest, for example <code>v0.1.0</code>. It must start with <code>v</code>.</>],
          ["ASPIS_INSTALL_DIR", "Install into this folder instead of the default."],
        ]}
      />
      <p>Pass a variable to <code>sh</code>, not to <code>curl</code>:</p>
      <Code>{`curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | ASPIS_INSTALL_DIR="$HOME/bin" sh`}</Code>

      <h2 id="script-windows">Install with the script on Windows</h2>
      <p>In PowerShell, install the client:</p>
      <Code lang="powershell">{`irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1 | iex`}</Code>
      <p>
        The script installs to <code>%LOCALAPPDATA%\Programs\aspis</code> and adds that folder to your user <code>PATH</code>.
        It does not need admin rights. Like the macOS and Linux script, it checks the download against{" "}
        <code>checksums.txt</code> and installs nothing on a mismatch. It also reads <code>ASPIS_VERSION</code> and{" "}
        <code>ASPIS_INSTALL_DIR</code>.
      </p>
      <p>
        To pass an option, run the script as a script block. <code>-Server</code> installs <code>aspd</code> only and{" "}
        <code>-Both</code> installs both:
      </p>
      <Code lang="powershell">{`& ([scriptblock]::Create((irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1))) -Both`}</Code>
      <Callout type="note">
        <p>
          When the script changes your <code>PATH</code>, it prints &quot;Open a new terminal to use it.&quot; The terminal you
          ran it in still has the old <code>PATH</code>.
        </p>
      </Callout>

      <h2 id="homebrew">Install with Homebrew</h2>
      <p>On macOS or Linux with Homebrew:</p>
      <Code>{`brew install ichigo-k/tap/asp`}</Code>
      <p>The server helper has its own formula:</p>
      <Code>{`brew install ichigo-k/tap/aspd`}</Code>
      <Callout type="warning">
        <p>
          On a server, prefer the script. The sshd setup step runs <code>aspd</code> as root from a path with no spaces, and the
          server guide assumes <code>/usr/local/bin/aspd</code>.
        </p>
      </Callout>

      <h2 id="scoop">Install with Scoop</h2>
      <p>On Windows with Scoop, add the bucket once, then install:</p>
      <Code lang="powershell">{`scoop bucket add ichigo-k https://github.com/ichigo-k/scoop-bucket
scoop install asp`}</Code>

      <h2 id="manual">Install by hand</h2>
      <p>
        Every release is on{" "}
        <a href="https://github.com/ichigo-k/aspis-releases/releases/latest">GitHub Releases</a>. Each program has one archive
        per system and CPU:
      </p>
      <Code lang="text" title="File names">{`asp_<version>_<os>_<arch>.tar.gz     # linux, darwin
asp_<version>_windows_<arch>.zip
aspd_<version>_<os>_<arch>.tar.gz
aspd_<version>_windows_<arch>.zip
checksums.txt                        # SHA-256 of every archive`}</Code>
      <p>
        Download the archive and <code>checksums.txt</code> into one folder, then check the archive. On Linux:
      </p>
      <Code>{`sha256sum --check --ignore-missing checksums.txt`}</Code>
      <p>On macOS, use <code>shasum</code>:</p>
      <Code>{`shasum -a 256 --check --ignore-missing checksums.txt`}</Code>
      <p>On Windows, compare this hash with the line for your file in <code>checksums.txt</code>:</p>
      <Code lang="powershell">{`Get-FileHash .\\asp_<version>_windows_amd64.zip -Algorithm SHA256`}</Code>
      <p>
        Then unpack the archive and put <code>asp</code> (or <code>asp.exe</code>) in a folder on your <code>PATH</code>.
      </p>

      <h2 id="path">Check your PATH</h2>
      <p>Make sure the shell can find the program:</p>
      <Code>{`asp version`}</Code>
      <p>
        If the shell says the command is not found, the install folder is not on your <code>PATH</code>. The macOS and Linux
        script warns you about this:
      </p>
      <Code lang="text">{`Note: /home/you/.local/bin is not in your PATH. Add this line to your shell profile:
  export PATH="/home/you/.local/bin:$PATH"`}</Code>
      <p>
        Add the line to <code>~/.bashrc</code>, <code>~/.zshrc</code> or your shell&apos;s profile, then open a new terminal.
      </p>

      <h2 id="update">Update</h2>
      <p>
        <code>asp</code> never replaces itself. Once a day at most, it checks GitHub for a newer release and prints one line on
        stderr after a command:
      </p>
      <Code lang="text">{`asp 0.2.0 is out (you have 0.1.0). Run: asp update`}</Code>
      <p>
        The check only runs in a terminal, waits at most a moment, and stays quiet on any error. Set{" "}
        <code>ASPIS_NO_UPDATE_CHECK=1</code> to turn it off.
      </p>
      <p>
        <code>asp update</code> checks right away and prints the upgrade command that matches how you installed <code>asp</code>:
      </p>
      <Code>{`asp update`}</Code>
      <Code lang="text">{`asp 0.1.0
Newer version: v0.2.0
To upgrade, run:
  curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh
Downloads: https://github.com/ichigo-k/aspis-releases/releases/latest`}</Code>
      <p>
        If you installed with Homebrew, it suggests <code>brew upgrade asp</code>. With Scoop, it suggests{" "}
        <code>scoop update asp</code>. On Windows with the script, it suggests the PowerShell install line. Running the install
        script again replaces the old program.
      </p>
      <p>
        On the server, <code>aspd version</code> prints the version and, in a terminal, the same kind of notice with the{" "}
        <code>aspd</code> upgrade command.
      </p>

      <h2 id="uninstall">Uninstall</h2>
      <p>The scripts have no uninstall option. Remove the files they wrote.</p>
      <p>On macOS or Linux, delete the program from the folder the script printed:</p>
      <Code>{`rm ~/.local/bin/asp`}</Code>
      <p>
        On Windows, delete <code>%LOCALAPPDATA%\Programs\aspis</code> and remove that folder from your user <code>PATH</code>{" "}
        in the environment variables settings.
      </p>
      <p>
        With Homebrew use <code>brew uninstall asp</code>, and with Scoop use <code>scoop uninstall asp</code>.
      </p>
      <Callout type="note">
        <p>
          Removing <code>asp</code> leaves your saved servers in place. They live in <code>~/.ssh/aspis_config</code>, and plain{" "}
          <code>ssh &lt;name&gt;</code> keeps using them. See <a href="/docs/servers">Saved servers</a>.
        </p>
      </Callout>

      <h2 id="troubleshooting">Troubleshooting</h2>
      <h3 id="err-checksum">checksum mismatch</h3>
      <Code lang="text">{`install: checksum mismatch for asp_0.1.0_linux_amd64.tar.gz, nothing installed`}</Code>
      <p>The download did not match <code>checksums.txt</code>. Nothing was installed. Run the script again. If it keeps failing, download by hand and check the file.</p>
      <h3 id="err-latest">could not find the latest release</h3>
      <p>
        The script could not read the newest release tag from GitHub. Check that the server can reach <code>github.com</code>, or
        set <code>ASPIS_VERSION</code> to a tag.
      </p>
      <h3 id="err-unsupported">unsupported system or CPU</h3>
      <p>
        The macOS and Linux script supports Linux and macOS on amd64 and arm64. On Windows it tells you to use{" "}
        <code>install.ps1</code>.
      </p>

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li><a href="/docs/getting-started/server-setup">Set up a server</a> with <code>aspd</code>.</li>
        <li>Follow the <a href="/docs/getting-started/quickstart">Quickstart</a>.</li>
      </ul>
    </DocPage>
  );
}
