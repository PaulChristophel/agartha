import { isDict } from 'src/utils/ansi.ts';

import source from './runnerCheck.py?raw';
import { ask, command } from '../playbooks/salt.ts';

// The path is the one that runs get from ansiblePath in server/runs/master.go.
export const SCRIPT = `# Agartha runner check
for dir in /opt/saltstack/salt/extras-*/bin; do
  [ ! -x "$dir/ansible-playbook" ] || PATH="$PATH:$dir"
done
PATH="$PATH:/opt/saltstack/salt/bin"
export PATH
exec python3 -c '${source}'`;

// How long to wait, in milliseconds: for a runner that may be down, and for the check.
const FIRST_ANSWER = 20_000;
const CHECK = 150_000;

export interface CheckItem {
  name: string;
  state: 'ok' | 'warning' | 'error';
  /** What is there, such as a version. */
  found: string;
  /** What to do about it, if it isn't ok. */
  advice?: string;
  /** What a command printed. */
  output?: string;
}

const text = (value: unknown) => (typeof value === 'string' ? value : '');

const olderThan = (version: string, major: number, minor: number) => {
  const [a = 0, b = 0] = version.split('.').map((part) => parseInt(part, 10));
  return a < major || (a === major && b < minor);
};

// The oldest version that the tests of Agartha cover.
const TESTED = [2, 16] as const;

/** Reads the version of Ansible. Before ansible-core, the first line was “ansible-playbook 2.9.27”. */
const versionIn = (about: string) =>
  /\[core ([^\]\s]+)/.exec(about)?.[1] ?? /^ansible-playbook (\d\S*)/m.exec(about)?.[1] ?? '';

/** Says what is wrong with an Ansible that starts but whose results can’t be read. */
const unreadable = (version: string) =>
  olderThan(version, 2, 11)
    ? `Agartha can’t read the results of Ansible ${version}. Use ansible-core ${TESTED.join('.')} or later.`
    : 'Often the collection ansible.posix is missing. Install it for all users: ansible-galaxy collection install ansible.posix -p /usr/share/ansible/collections';

const untested = `Agartha is only tested with ansible-core ${TESTED.join('.')} and later. This version may work.`;

/** Describes the other versions of Ansible on the runner, which runs can choose by name. */
function readEnvironments(value: unknown): CheckItem[] {
  if (!Array.isArray(value)) return [];
  return value.filter(isDict).map((entry) => {
    const name = `Ansible environment ${text(entry.name)}`;
    const about = text(entry.version);
    const version = versionIn(about);
    if (!version) {
      return {
        name,
        state: 'error',
        found: 'Doesn’t start',
        advice: 'Install it again, or remove its folder in /opt/agartha/ansible.',
        output: text(entry.error),
      };
    }
    const own = /python version = (\d\S*)/.exec(about)?.[1];
    const found = `${version}${own ? ` with Python ${own}` : ''}`;
    if (!entry.works) {
      return {
        name,
        state: 'error',
        found,
        advice: unreadable(version),
        output: text(entry.error),
      };
    }
    const old = olderThan(version, ...TESTED);
    return { name, state: old ? 'warning' : 'ok', found, advice: old ? untested : undefined };
  });
}

/** Turns what the check printed into a list of what is there and what is missing. */
export function readCheck(printed: string): CheckItem[] {
  const facts: unknown = JSON.parse(printed);
  if (!isDict(facts)) throw new Error('The answer of the runner can’t be read.');
  const items: CheckItem[] = [];

  const python = text(facts.python);
  const oldPython = olderThan(python, 3, 6);
  items.push({
    name: 'Python for Agartha',
    state: oldPython ? 'error' : 'ok',
    found: python,
    advice: oldPython ? 'Agartha needs Python 3.6 or later on the runner.' : undefined,
  });
  items.push({
    name: 'UTF-8 locale',
    state: facts.locale ? 'ok' : 'error',
    found: text(facts.locale) || 'Missing',
    advice: facts.locale ? undefined : 'Install the locale C.UTF-8 or en_US.UTF-8.',
  });

  const about = text(facts.version);
  const version = versionIn(about);
  if (!facts.ansible) {
    items.push({
      name: 'Ansible',
      state: 'error',
      found: 'Missing',
      advice: 'Install Ansible, and make sure that ansible-playbook is on the path of the minion.',
    });
  } else if (!about || !version) {
    items.push({
      name: 'Ansible',
      state: 'error',
      found: `${text(facts.ansible)} doesn’t start`,
      advice: 'Its Python may be missing, or not fit this version of Ansible.',
      output: text(facts.error),
    });
  } else {
    const own = /python version = (\d\S*)/.exec(about)?.[1];
    const old = olderThan(version, ...TESTED);
    items.push({
      name: 'Ansible',
      state: old ? 'warning' : 'ok',
      advice: old ? untested : undefined,
      found: `${version}${own ? ` with Python ${own}` : ''}, ${text(facts.ansible)}`,
    });
    items.push({
      name: 'Results that Agartha can read',
      state: facts.works ? 'ok' : 'error',
      found: facts.works ? 'A test playbook worked' : 'A test playbook failed',
      advice: facts.works ? undefined : unreadable(version),
      output: facts.works ? undefined : text(facts.error),
    });
  }
  items.push(...readEnvironments(facts.environments));

  const missing = [!facts.ssh && 'ssh', !facts.ssh_keyscan && 'ssh-keyscan'].filter(Boolean);
  items.push({
    name: 'OpenSSH client',
    state: missing.length > 0 ? 'error' : 'ok',
    found: missing.length > 0 ? `Missing: ${missing.join(', ')}` : 'Installed',
    advice: missing.length > 0 ? 'Install the OpenSSH client.' : undefined,
  });
  // Ansible signs in with passwords on its own since ansible-core 2.19.
  const needed = !version || olderThan(version, 2, 19);
  if (facts.sshpass || needed) {
    items.push({
      name: 'sshpass',
      state: facts.sshpass ? 'ok' : 'warning',
      found: facts.sshpass ? 'Installed' : 'Missing',
      advice: facts.sshpass
        ? undefined
        : 'Install it if you sign in to devices with passwords. SSH keys work without it, and so does ansible-core 2.19 or later.',
    });
  }
  items.push({ name: 'Runs as', state: 'ok', found: text(facts.user) });
  return items;
}

/** Finds out whether a minion has what a runner needs. It changes nothing there. */
export async function checkRunner(runner: string): Promise<CheckItem[]> {
  const target = { tgt: runner, tgtType: 'list' };
  const ready = await ask(command({ ...target, fun: 'test.ping' }), FIRST_ANSWER);
  if (Object.keys(ready).length === 0) throw new Error(`Salt knows no minion named ${runner}.`);
  if (ready[runner] !== true) throw new Error(`The runner ${runner} didn’t answer.`);

  const answers = await ask(
    command({
      ...target,
      fun: 'cmd.run_all',
      args: [SCRIPT],
      kwargs: { shell: '/bin/sh', python_shell: true },
    }),
    CHECK
  );
  const answer = answers[runner];
  if (answer === false || answer === undefined) {
    throw new Error(`The runner ${runner} didn’t finish the check in time.`);
  }
  if (!isDict(answer)) throw new Error(`The check failed: ${String(answer)}`);
  if (answer.retcode === 127) {
    throw new Error('The runner has no python3 on its path, which Agartha needs.');
  }
  if (answer.retcode !== 0) {
    throw new Error(`The check failed: ${text(answer.stderr) || text(answer.stdout)}`);
  }
  return readCheck(text(answer.stdout));
}
