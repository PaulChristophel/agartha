import { sessionStore } from 'src/api/session.ts';

const KEY = 'agartha.recent-commands';
const MAX = 50;

/** The words by which the audit log of the server finds secrets. */
const SECRET = /passw|passphrase|chpass|secret|token|credential|api[_-]?key|private[_-]?key/i;

export interface RecentCommand {
  /** What the user ran, as a command line. */
  line: string;
  /** The address that fills in the form, if the command came from there. */
  path?: string;
}

const user = () => sessionStore.getSnapshot().authUser?.username ?? '';

/**
 * The commands that the user ran in this browser tab, oldest first. Closing the tab forgets
 * them, and the next user of it doesn't get them.
 */
export function recentCommands(): RecentCommand[] {
  try {
    const stored = JSON.parse(sessionStorage.getItem(KEY) ?? '') as {
      user: string;
      commands: RecentCommand[];
    };
    return stored.user === user() ? stored.commands : [];
  } catch {
    return [];
  }
}

/** Keeps a command, unless it may have a secret in it. */
export function rememberCommand(line: string, path?: string) {
  if (SECRET.test(line)) return;
  const commands = [
    ...recentCommands().filter((known) => known.line !== line),
    { line, path },
  ].slice(-MAX);
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ user: user(), commands }));
  } catch {
    // Without storage, there are no recent commands.
  }
}

export function forgetCommands() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // Then there is nothing to forget either.
  }
}
