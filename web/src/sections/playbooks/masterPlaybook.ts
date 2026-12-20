import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isDict } from 'src/utils/ansi.ts';

import { isApiError } from 'src/api/client.ts';

import stopper from './master/stop.py?raw';
import program from './master/program.py?raw';
import reporter from './master/reporter.py?raw';
import { ask, call, start, command } from './salt.ts';
import progress from './master/agartha_progress.py?raw';
import { FIRST_ANSWER, type PlaybookRun, type PlaybookStart } from './runPlaybook.ts';

// Salt's own pip puts Ansible in a folder that isn't on the path.
const SETUP = `for dir in /opt/saltstack/salt/extras-*/bin; do
  [ ! -x "$dir/ansible-playbook" ] || PATH="$PATH:$dir"
done
PATH="$PATH:/opt/saltstack/salt/bin"
export PATH`;

/** masterRunOf reads the first line. The code may not contain single quotes. */
const scriptFor = (
  { id, content_version }: PlaybookDetail,
  run: string
) => `# Agartha playbook ${id} version ${content_version} run ${run}
${SETUP}
if ! command -v ansible-playbook >/dev/null; then
  echo 'Ansible is not installed on the Salt master.' >&2
  exit 1
fi
exec python3 -c '${program}' ${run}`;

const newRunId = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, '0')
  ).join('');

const onMaster = (script: string, kwargs: Record<string, unknown> = {}) =>
  command({
    client: 'runner',
    fun: 'salt.cmd',
    args: ['cmd.run_all', script],
    kwargs: { ...kwargs, shell: '/bin/sh', python_shell: true },
  });

/** Ansible reads JSON inventories as YAML. */
const inventoryOf = (minions: string[], groups: string[]) => {
  const hosts = Object.fromEntries(minions.map((id) => [id, {}]));
  return {
    all: {
      hosts,
      vars: { ansible_connection: 'community.general.saltstack' },
      children: Object.fromEntries(groups.map((name) => [name, { hosts }])),
    },
  };
};

/**
 * Runs a playbook on the Salt master, from where Ansible reaches the minions through Salt. They need
 * Python but not Ansible. Salt requires the permission to use the runner salt.cmd for this.
 */
export async function runFromMaster(
  playbook: PlaybookDetail,
  run: PlaybookRun
): Promise<PlaybookStart> {
  const answers = await ask(
    command({ tgt: run.tgt, tgtType: run.tgtType, fun: 'test.ping' }),
    FIRST_ANSWER
  );
  const ids = Object.keys(answers).sort();
  if (ids.length === 0) throw new Error('No minions matched the target.');
  const minions = ids.filter((id) => answers[id] === true);
  const problems = ids
    .filter((id) => answers[id] !== true)
    .map((minion) => ({ minion, message: 'The minion did not answer.' }));
  if (minions.length === 0) return { problems };

  const job = {
    check: run.check,
    tags: run.tags,
    'skip-tags': run.skipTags,
    variables: run.variables,
    inventory: inventoryOf(minions, [...new Set(run.groups)].sort()),
    requirements: playbook.requirements,
    entry: playbook.archive ? playbook.entry : 'playbook.yml',
    content: playbook.archive ? '' : playbook.content,
    archive: playbook.archive,
    files: { 'reporter.py': reporter, 'agartha_progress.py': progress },
  };
  try {
    const { jid } = await start(
      onMaster(scriptFor(playbook, newRunId()), {
        stdin: JSON.stringify(job),
        stdin_raw_newlines: true,
      })
    );
    if (!jid) throw new Error('Salt did not start the playbook.');
    return { jid, problems };
  } catch (error) {
    if (isApiError(error) && (error.status === 401 || error.status === 403)) {
      throw new Error(
        'Your Salt permissions don’t let you run commands on the master (salt.cmd).',
        {
          cause: error,
        }
      );
    }
    throw error;
  }
}

/** Stops a run. Returns false if the master doesn't run it, for example because it has finished. */
export async function stopOnMaster(run: string): Promise<boolean> {
  if (!/^[0-9a-f]+$/.test(run)) throw new Error('The run has no valid ID.');
  const result = await call(
    onMaster(`# Agartha stop run ${run}\n${SETUP}\nexec python3 -c '${stopper}' ${run}`)
  );
  const answer = isDict(result) && typeof result.stdout === 'string' ? result.stdout.trim() : '';
  if (answer === 'stopping') return true;
  if (answer === 'not running') return false;
  const reason = isDict(result) ? result.stderr : result;
  throw new Error(
    typeof reason === 'string' && reason ? reason : 'The Salt master did not stop the playbook.'
  );
}
