// Real output from asp v0.1.0, captured by building cmd/asp and running it
// on Windows against a throwaway home folder (so it never touched a real
// ~/.ssh). Hosts are documentation addresses. Re-capture after a release if
// the help text changes. Commands that need a server (sessions, sharing)
// cannot be captured this way; the page labels those as examples.

export const helpOutput = `asp: SSH with sessions that survive, sharing, and a shield.

usage: asp <server>            connect to a saved server
       asp <command> [args]

Files and ports:
  cp [-r] [-p] [-q] <src>... <dst>               copy files, scp syntax (resumable)
  fwd <server> [<local>:]<port> [--remote-host <host>] forward a port
  pull [-q] <server>:<path>... <local>           download files (resumable)
  push [-q] <local>... <server>:<path>           upload files (resumable)

Keys:
  keys [new [--passkey]]                         list or create keys

Servers:
  add <name> <user@host> [-p port]               save a server
  connect <name>                                 connect to a saved server
  ls                                             list saved servers
  rm <name>                                      remove a saved server
  update                                         check for a newer asp and show how to upgrade

Sessions:
  attach <server> <session>                      attach to a session
  detach                                         detach from the current session
  kill <server> <session>                        end a session
  new <server> <session>                         start a session
  sessions <server>                              list sessions

Shared sessions:
  share <server> <session> [--read-only] [--minutes N] make a one-time invite code
  join <host> <session> --code <code> [--as <name>]    join a shared session
  who <server> <session>                         show who is in a session
  kick <server> <session> <guest>                remove a guest at once
  unshare <server> <session>                     stop sharing and remove all guests`;

export const serversOutput = `$ asp add web you@203.0.113.10
saved web (you@203.0.113.10). Connect with: asp web
$ asp add db deploy@203.0.113.20 -p 2222
saved db (deploy@203.0.113.20:2222). Connect with: asp db
$ asp ls
NAME  TARGET
db    deploy@203.0.113.20:2222
web   you@203.0.113.10
$ asp rm db
removed db`;

export const usageOutput = `$ asp share
usage: asp share <server> <session> [--read-only] [--minutes N]
$ echo $?
2`;
