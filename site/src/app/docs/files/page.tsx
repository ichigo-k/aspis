import type { Metadata } from "next";
import { Callout, Code, DocPage, Options, Planned, Prereqs, Step, Steps } from "../parts";

export const metadata: Metadata = {
  title: "File transfer",
  description: "Copy files to and from a server with scp syntax. A copy cut off by a dropped connection resumes where it stopped.",
};

export default function Page() {
  return (
    <DocPage
      href="/docs/files"
      title="File transfer"
      lead="asp push, pull and cp copy files and folders with the scp syntax you already know. If the connection drops halfway, asp reconnects and carries on from the last byte that arrived, and checks the whole file before it puts it in place."
    >
      <Prereqs>
        <li>
          <code>asp</code> on your laptop and a saved server. See <a href="/docs/servers">Saved servers</a>.
        </li>
        <li>
          <code>aspd</code> on the server for resuming. Without it, asp falls back to plain <code>scp</code>. See{" "}
          <a href="/docs/getting-started/server-setup">Set up a server</a>.
        </li>
      </Prereqs>

      <h2 id="commands">The commands</h2>
      <Options
        head={["Command", "What it does"]}
        rows={[
          ["asp push [-q] <local>... <server>:<path>", "Upload one or more local files or folders."],
          ["asp pull [-q] <server>:<path>... <local>", "Download one or more files or folders."],
          ["asp cp [-r] [-p] [-q] <src>... <dst>", "Copy in either direction, scp syntax."],
        ]}
      />
      <p>
        A remote path is written <code>server:path</code>, where <code>server</code> is the name of a saved server. A
        relative path starts in your home folder on the server, and <code>~</code> and <code>~/...</code> work too.
      </p>

      <h3 id="flags">Flags</h3>
      <Options
        head={["Flag", "What it does"]}
        rows={[
          ["-q", "Quiet. Do not show the progress line."],
          ["-r", "Accepted so scp commands work unchanged. Folders are always copied with everything inside them."],
          ["-p", "Accepted for scp. asp always keeps file modes, so this only matters when asp falls back to scp."],
          ["--", "Ends the flags. Use it before a path that starts with -."],
        ]}
      />
      <p>
        Flags go before the paths and can be combined, for example <code>-rq</code>.
      </p>

      <h2 id="upload">Upload files</h2>
      <Steps>
        <Step title="Upload one file">
          <Code>asp push ./backup.tar web:/srv/backups/</Code>
          <p>
            If <code>/srv/backups</code> is a folder on the server, the file goes inside it as{" "}
            <code>/srv/backups/backup.tar</code>. If the path does not exist, the file is saved under that name.
          </p>
        </Step>
        <Step title="Upload a folder">
          <Code>asp push ./build web:/srv/app</Code>
          <p>The folder and everything in it is copied. You do not need <code>-r</code>.</p>
        </Step>
        <Step title="Upload several files at once">
          <Code>asp push notes.txt report.pdf web:docs</Code>
          <p>
            With more than one source, the destination must be a folder that already exists. Otherwise asp stops with{" "}
            <code>docs is not a directory</code>.
          </p>
        </Step>
      </Steps>

      <h2 id="download">Download files</h2>
      <Code>{`asp pull web:/var/log/app.log .
asp pull web:/srv/app/config web:/srv/app/data ./copy`}</Code>
      <p>
        The same rules apply. Several sources must all come from the same server, and the local destination must be a
        folder that exists.
      </p>

      <h2 id="cp">Copy with scp syntax</h2>
      <p>
        <code>asp cp</code> takes the same arguments as <code>scp</code>. It works out which way the copy goes from where
        the colon is:
      </p>
      <Code>{`asp cp -r ./site web:/srv/www
asp cp web:~/dump.sql .`}</Code>
      <p>
        asp uses its own resumable transfer when one side is local, the other side is a single saved server, and that
        server has <code>aspd</code>. Everything else goes straight to <code>scp</code> with the flags you gave:
      </p>
      <ul>
        <li>a host that is not a saved server, such as <code>you@1.2.3.4:file</code> or an alias from your <code>~/.ssh/config</code></li>
        <li>a copy between two servers, or between two local paths</li>
        <li>a server without <code>aspd</code></li>
      </ul>
      <Callout type="tip">
        <p>
          On Windows, <code>C:\path</code> and <code>C:/path</code> are read as local drive paths, not as a server called{" "}
          <code>C</code>.
        </p>
      </Callout>

      <h2 id="progress">Progress</h2>
      <p>
        asp shows one line per file on stderr with the name, percent done, bytes copied, total size and speed. Use{" "}
        <code>-q</code> to turn it off.
      </p>
      <Code lang="text">backup.tar   42%  1.2 GB / 2.9 GB  48.3 MB/s</Code>

      <h2 id="resume">How resuming works</h2>
      <p>
        asp starts <code>aspd xfer</code> on the server over a normal SSH connection and sends the files through it. It runs
        as your user, so it can read and write exactly what you could in a shell. ssh does the encryption.
      </p>
      <ol>
        <li>
          Each file is written to <code>&lt;name&gt;.asp-partial</code> next to where it will end up. On an upload that file
          is on the server. On a download it is on your laptop.
        </li>
        <li>
          When the last byte arrives, the receiver checks the SHA-256 of the whole file against the sender&apos;s. Only if
          they match is the partial file renamed to its real name. A half-copied file never appears under the real name.
        </li>
        <li>
          On the next try, asp compares the SHA-256 of the partial file with the same number of bytes from the start of the
          source. If they match, the copy carries on from there. If not, it starts that file again from zero.
        </li>
      </ol>

      <h3 id="cut-connection">When the connection is cut</h3>
      <p>
        If the connection drops during a copy, asp waits and reconnects, then skips files it already finished in this run
        and resumes the one that was cut off:
      </p>
      <Code lang="text">{`asp: connection lost: <reason>; resuming in 1s (try 1/30)
backup.tar   61%  1.8 GB / 2.9 GB  41.0 MB/s  (resumed at 1.2 GB)`}</Code>
      <p>
        The wait doubles after each failed try and stops growing at 15 seconds. After 30 tries asp gives up
        with <code>connection lost; gave up after 30 tries</code>. The partial file stays where it is, so running the same
        command again resumes it.
      </p>
      <Callout type="note">
        <p>
          A new run of the command does not remember which files finished last time. Files that were already copied are sent
          again in full. Only the file that was cut off resumes.
        </p>
      </Callout>
      <p>
        If the very first connection fails, asp does not retry. It shows the ssh error so you can fix it.
      </p>

      <h2 id="scp-fallback">Without aspd on the server</h2>
      <p>If the server cannot run <code>aspd xfer</code>, asp says so and hands the copy to scp:</p>
      <Code lang="text">asp: aspd not available on web, using scp (no resume)</Code>
      <p>
        scp is run with <code>-r</code>, plus <code>-p</code> and <code>-q</code> if you gave them. A cut scp copy starts
        again from the beginning.
      </p>

      <h2 id="limits">What is and is not copied</h2>
      <ul>
        <li>Regular files and folders are copied. Folders are created first and get their modes at the end.</li>
        <li>
          Symlinks are skipped with a warning, such as <code>asp: skipping symlink &lt;path&gt;</code>. Other special
          files (sockets, devices) are skipped with <code>asp: skipping special file ...</code>.
        </li>
        <li>
          File modes are kept. From Windows, which has no Unix modes, the server uses 0644 for files and 0755 for folders.
        </li>
        <li>
          On a download, names that come from the server are checked so nothing is written outside your destination folder.
        </li>
        <li>
          Resuming sends the missing bytes of a file. Sending only the parts of a file that changed is not built yet.{" "}
          <Planned />
        </li>
      </ul>

      <h2 id="common-errors">Common errors</h2>
      <Options
        head={["Message", "What it means"]}
        rows={[
          ["push copies local files to <server>:<path> (use asp cp for other copies)", "The last argument of push must be a remote path, and the sources must be local."],
          ["pull copies <server>:<path> to a local path (use asp cp for other copies)", "The sources of pull must be remote, on one server, and the destination local."],
          ["<dst> is not a directory", "You gave more than one source, so the destination must be an existing folder."],
          ["<path>: no such file or directory", "The remote source of a pull does not exist."],
          ["checksum mismatch for <file>; partial removed, retry to start over", "The finished file did not match the source. The partial file was deleted. Run the command again."],
          ["no such server: <name> (see `asp ls`)", "push and pull only take saved servers. Use asp cp for other hosts."],
        ]}
      />

      <h2 id="next-steps">Next steps</h2>
      <ul>
        <li>
          <a href="/docs/port-forwarding">Forward a port</a> to reach a database or admin page on the server.
        </li>
        <li>
          Keep a shell running with <a href="/docs/sessions">Sessions</a>.
        </li>
        <li>
          See every command in <a href="/docs/reference/asp">asp commands</a>.
        </li>
      </ul>
    </DocPage>
  );
}
