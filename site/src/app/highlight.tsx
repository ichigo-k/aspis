import type { ReactNode } from "react";

// Colours one line of a shell command. No library: it only needs to look
// right for the short commands in these docs.
//
//   command (asp, curl, sudo)   lime
//   subcommand (new, push)      orange
//   flags (-q, --read-only)     blue
//   quoted text, flag values    green
//   URLs and paths              teal
//   | && ; > and \              grey
//   <placeholders>, VAR=        amber
const TOKEN =
  /("[^"]*"|'[^']*')|(&&|\|\||\||;|>>?|\\$)|(<[A-Za-z][^<>\s]*>)|(--?[A-Za-z][\w-]*)(=("[^"]*"|'[^']*'|\S*))?|(\S+)|(\s+)/g;

const PREFIX = new Set(["sudo", "env", "time", "exec"]);

function Tok({ k, children }: { k: string; children: ReactNode }) {
  return <span className={k}>{children}</span>;
}

export function highlightShell(line: string): ReactNode[] {
  const out: ReactNode[] = [];
  let expectCmd = true;
  let sawSub = false;
  let i = 0;

  for (const m of line.matchAll(TOKEN)) {
    const [text, str, op, ph, flag, eqval, val, word, space] = [m[0], m[1], m[2], m[3], m[4], m[5], m[6], m[7], m[8]];
    const key = i++;

    if (space) {
      out.push(text);
    } else if (str) {
      out.push(<Tok key={key} k="text-tok-str">{text}</Tok>);
    } else if (op) {
      if (op !== ">" && op !== ">>" && op !== "\\") {
        expectCmd = true;
        sawSub = false;
      }
      out.push(<Tok key={key} k="text-tok-op">{text}</Tok>);
    } else if (ph) {
      out.push(<Tok key={key} k="text-tok-var">{text}</Tok>);
    } else if (flag) {
      out.push(
        <span key={key}>
          <Tok k="text-tok-flag">{flag}</Tok>
          {eqval !== undefined && (
            <>
              <Tok k="text-tok-op">=</Tok>
              <Tok k="text-tok-str">{val}</Tok>
            </>
          )}
        </span>,
      );
    } else if (word) {
      if (/^[A-Z_][A-Z0-9_]*=/.test(word)) {
        out.push(<Tok key={key} k="text-tok-var">{text}</Tok>);
      } else if (expectCmd) {
        out.push(<Tok key={key} k="text-tok-cmd">{text}</Tok>);
        if (!PREFIX.has(word)) {
          expectCmd = false;
          sawSub = false;
        }
      } else if (/[/~]|^\.|:\/\//.test(word)) {
        out.push(<Tok key={key} k="text-tok-path">{text}</Tok>);
      } else if (!sawSub && /^[a-z][a-z0-9-]*$/.test(word)) {
        sawSub = true;
        out.push(<Tok key={key} k="text-tok-sub">{text}</Tok>);
      } else {
        out.push(text);
      }
    } else {
      out.push(text);
    }
  }
  return out;
}
