import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isApiError } from 'src/api/client.ts';

import { ask, start, command } from './salt.ts';
import { FIRST_ANSWER, type PlaybookRun, type PlaybookStart } from './runPlaybook.ts';

/**
 * Runs on the master with the input of the job as JSON on stdin, so that no shell ever reads what
 * users enter. It works in a temporary folder, because the master's disk may not last. The code may
 * not contain single quotes.
 */
const PROGRAM = `
import base64, io, json, locale, os, shutil, subprocess, sys, tempfile, zipfile

def fail(message):
    print(message, file=sys.stderr)
    sys.exit(1)

# Ansible needs UTF-8, but Salt sets the C locale for commands.
for name in [name for name in os.environ if name == "LANG" or name.startswith(("LANGUAGE", "LC_"))]:
    del os.environ[name]
for name in ("C.UTF-8", "en_US.UTF-8"):
    try:
        locale.setlocale(locale.LC_ALL, name)
    except locale.Error:
        continue
    os.environ["LC_ALL"] = name
    break
else:
    fail("The Salt master has no UTF-8 locale, which Ansible needs. Install C.UTF-8 or en_US.UTF-8 there.")

job = json.load(sys.stdin)
os.umask(0o077)
base = tempfile.mkdtemp(prefix="agartha-")
try:
    project = os.path.join(base, "project")
    os.mkdir(project)
    if job["archive"]:
        zipfile.ZipFile(io.BytesIO(base64.b64decode(job["archive"]))).extractall(project)
    else:
        with open(os.path.join(project, job["entry"]), "w", encoding="utf-8") as file:
            file.write(job["content"])
    for name in ("inventory", "variables"):
        with open(os.path.join(base, name + ".json"), "w", encoding="utf-8") as file:
            json.dump(job[name], file)

    os.environ.update(ANSIBLE_HOME=os.path.join(base, "ansible"), ANSIBLE_NOCOLOR="1", ANSIBLE_RETRY_FILES_ENABLED="0")
    folder = os.path.dirname(job["entry"]) or "."
    for item in job["requirements"]:
        kind = item["type"]
        done = subprocess.run(
            ["ansible-galaxy", kind, "install", "-r", item["file"], "-p", os.path.join(folder, kind + "s")],
            cwd=project, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
            encoding="utf-8", errors="replace",
        )
        if done.returncode:
            fail("The requirements can\\u2019t be installed:\\n" + done.stdout)

    os.environ["ANSIBLE_STDOUT_CALLBACK"] = "ansible.posix.json"
    arguments = ["--inventory", os.path.join(base, "inventory.json")]
    arguments += ["--extra-vars", "@" + os.path.join(base, "variables.json")]
    arguments += ["--" + name + "=" + job[name] for name in ("tags", "skip-tags") if job[name]]
    if job["check"]:
        arguments += ["--check", "--diff"]
    status = subprocess.run(["ansible-playbook", *arguments, job["entry"]], cwd=project, stdin=subprocess.DEVNULL).returncode
finally:
    shutil.rmtree(base, ignore_errors=True)
sys.exit(status)
`;

// Salt's own pip puts Ansible in a folder that isn't on the path.
const scriptFor = ({
  id,
  content_version,
}: PlaybookDetail) => `# Agartha playbook ${id} version ${content_version}
for dir in /opt/saltstack/salt/extras-*/bin; do
  [ ! -x "$dir/ansible-playbook" ] || PATH="$PATH:$dir"
done
PATH="$PATH:/opt/saltstack/salt/bin"
export PATH
if ! command -v ansible-playbook >/dev/null; then
  echo 'Ansible is not installed on the Salt master.' >&2
  exit 1
fi
exec python3 -c '${PROGRAM}'`;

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
  };
  try {
    const { jid } = await start(
      command({
        client: 'runner',
        fun: 'salt.cmd',
        args: ['cmd.run_all', scriptFor(playbook)],
        kwargs: {
          stdin: JSON.stringify(job),
          stdin_raw_newlines: true,
          shell: '/bin/sh',
          python_shell: true,
        },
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
