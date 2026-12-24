import { red, cyan, clean, green, isDict, scalar, type Dict, lightYellow } from './ansi.ts';

/** Formats the JSON that ansible.playbooks returns like the ansible-playbook command does. */

interface PlaybookReturn extends Dict {
  plays: Dict[];
  stats: Record<string, unknown>;
}

export const isPlaybookReturn = (value: unknown): value is PlaybookReturn =>
  isDict(value) && Array.isArray(value.plays) && value.plays.every(isDict) && isDict(value.stats);

const heading = (text: string) => `${text} ${'*'.repeat(Math.max(3, 60 - text.length))}`;
const nameOf = (item: unknown) => (isDict(item) && item.name ? scalar(item.name) : 'unnamed');
const dicts = (value: unknown): Dict[] => (Array.isArray(value) ? value.filter(isDict) : []);
const colored = (text: string, color: (line: string) => string) =>
  text
    .replace(/\n$/, '')
    .split('\n')
    .map((line) => color(line))
    .join('\n');

const linesOf = (value: unknown): string[] => {
  if (value === undefined || value === null || value === '') return [];
  const text = typeof value === 'string' ? value : JSON.stringify(value, null, 4);
  return clean(text).replace(/\n$/, '').split('\n');
};

/** Shows the lines between the first and the last difference. */
function formatDiff(diff: Dict): string[] {
  if (typeof diff.prepared === 'string') return linesOf(diff.prepared);
  const before = linesOf(diff.before);
  const after = linesOf(diff.after);
  let start = 0;
  while (start < before.length && start < after.length && before[start] === after[start]) {
    start += 1;
  }
  let end = 0;
  while (
    end < before.length - start &&
    end < after.length - start &&
    before[before.length - 1 - end] === after[after.length - 1 - end]
  ) {
    end += 1;
  }
  const removed = before.slice(start, before.length - end).map((line) => red(`-${line}`));
  const added = after.slice(start, after.length - end).map((line) => green(`+${line}`));
  if (removed.length + added.length === 0) return [];
  const name = diff.after_header ?? diff.before_header;
  return [...(name ? [clean(scalar(name))] : []), ...removed, ...added];
}

/** What debug tasks print: a message, or the value of a variable. */
function debugText(result: Dict): string {
  if ('msg' in result) return linesOf(result.msg).join('\n');
  const shown = Object.entries(result).filter(
    ([key]) => !key.startsWith('_') && !['action', 'changed', 'failed', 'warnings'].includes(key)
  );
  return shown.map(([key, value]) => `${clean(key)}: ${linesOf(value).join('\n')}`).join('\n');
}

/** What Python or Ansible say if the Python of a machine is too old for this version of Ansible. */
const OLD_PYTHON =
  /future feature annotations is not defined|[Aa]nsible(-core)? requires (a minimum of )?Python/;
const OLD_PYTHON_ADVICE =
  'The Python on this machine is too old for this version of Ansible. Install a newer one there, or set the variable ansible_python_interpreter to the path of one.';

function formatResult(host: string, result: Dict, item?: string): string[] {
  const label = `[${clean(host)}]${item === undefined ? '' : ` => (item=${item})`}`;
  const lines: string[] = dicts(Array.isArray(result.diff) ? result.diff : [result.diff]).flatMap(
    formatDiff
  );
  if (result.unreachable || result.failed) {
    lines.push(red(`${result.unreachable ? 'unreachable' : 'failed'}: ${label}`));
    const problems = [result.msg, result.stderr, result.module_stderr, result.stdout];
    // Gathering facts runs modules of its own, and says only here why they failed.
    Object.entries(isDict(result.failed_modules) ? result.failed_modules : {}).forEach(
      ([name, module]) => {
        if (isDict(module)) problems.push(`${name}:`, module.msg, module.module_stderr);
      }
    );
    const shown = problems.flatMap(linesOf);
    if (shown.some((line) => OLD_PYTHON.test(line))) shown.push(OLD_PYTHON_ADVICE);
    shown.forEach((line) => lines.push(`    ${red(line)}`));
  } else if (result.skipped) {
    lines.push(cyan(`skipping: ${label}`));
  } else {
    const color = result.changed ? lightYellow : green;
    lines.push(color(`${result.changed ? 'changed' : 'ok'}: ${label}`));
    if (result._ansible_verbose_always) {
      const text = debugText(result);
      if (text) lines.push(colored(text, (line) => `    ${green(line)}`));
    }
  }
  return lines;
}

function formatTask({ task, hosts }: Dict): string[] {
  const results = Object.entries(isDict(hosts) ? hosts : {});
  return [
    '',
    heading(`TASK [${nameOf(task)}]`),
    ...results.flatMap(([host, result]) => {
      if (!isDict(result)) return [];
      const items = dicts(result.results);
      if (items.length === 0) return formatResult(host, result);
      return items.flatMap((item) =>
        formatResult(
          host,
          item,
          linesOf(item._ansible_item_label ?? item.item)
            .join(' ')
            .trim()
        )
      );
    }),
  ];
}

const COUNTS: [string, string, (text: string) => string][] = [
  ['ok', 'ok', green],
  ['changed', 'changed', lightYellow],
  ['unreachable', 'unreachable', red],
  ['failed', 'failures', red],
  ['skipped', 'skipped', cyan],
  ['rescued', 'rescued', lightYellow],
  ['ignored', 'ignored', cyan],
];

export function formatPlaybook(id: string, { plays, stats }: PlaybookReturn): string {
  const failed = Object.values(stats).some(
    (host) => isDict(host) && (Number(host.failures) > 0 || Number(host.unreachable) > 0)
  );
  const lines = [`${(failed ? red : green)(clean(id))}:`];
  plays.forEach((play) => {
    const tasks = dicts(play.tasks);
    lines.push('', heading(`PLAY [${nameOf(play.play)}]`));
    if (tasks.length === 0) {
      lines.push(lightYellow('Nothing ran. The play may not include this minion (hosts: all).'));
    }
    lines.push(...tasks.flatMap(formatTask));
  });
  lines.push('', heading('PLAY RECAP'));
  Object.entries(stats).forEach(([host, counts]) => {
    if (!isDict(counts)) return;
    const shown = COUNTS.map(([label, key, color]) => {
      const count = Number(counts[key] ?? 0);
      return count > 0 ? color(`${label}=${count}`) : `${label}=${count}`;
    });
    lines.push(`${clean(host)} : ${shown.join('  ')}`);
  });
  return lines.join('\n');
}

/** A playbook that Agartha ran on the Salt master, as stored by Salt. */
export interface MasterRun {
  id: string;
  version: string;
  /** Finds the progress of the run. Runs that older versions of Agartha started have none. */
  run?: string;
  result: unknown;
}

/** Recognizes the return of a job that the server started on the master. */
export function masterRunOf(value: unknown): MasterRun | null {
  if (!isDict(value) || value.fun !== 'runner.salt.cmd' || !Array.isArray(value.fun_args)) {
    return null;
  }
  const script: unknown = value.fun_args[1];
  const match =
    typeof script === 'string'
      ? /^# Agartha playbook (\d+) version (\d+)(?: run ([0-9a-f]+))?\n/.exec(script)
      : null;
  return match && { id: match[1], version: match[2], run: match[3], result: value.return };
}

/** A playbook that Agartha started on the runner of devices. */
export interface RunnerRun {
  /** Missing for connection tests, lookups and ad hoc commands. */
  playbook: { id: string; version: string } | null;
  /** Whether it ran one module without a playbook, with the output of a playbook. */
  adHoc: boolean;
  run: string;
}

/** Recognizes such a job by the data that Salt stored about it. */
export function runnerRunOf(load: unknown): RunnerRun | null {
  if (!isDict(load) || load.fun !== 'cmd.run_all' || !Array.isArray(load.arg)) return null;
  const script: unknown = load.arg[0];
  const match =
    typeof script === 'string'
      ? /^# Agartha (?:playbook (\d+) version (\d+)|connection test|inventory lookup|(ad hoc command)) run ([0-9a-f]+)\n/.exec(
          script
        )
      : null;
  return (
    match && {
      playbook: match[1] ? { id: match[1], version: match[2] } : null,
      adHoc: Boolean(match[3]),
      run: match[4],
    }
  );
}

/** Formats the lines that agartha_progress.py notes while a playbook runs. */
export function formatProgress(lines: string[]): string {
  return lines
    .flatMap((line) => {
      const text = clean(line);
      if (/^(PLAY|TASK|HANDLER) \[/.test(text)) return ['', heading(text)];
      if (/^(failed|unreachable):/.test(text)) return [red(text)];
      if (text.startsWith('changed:')) return [lightYellow(text)];
      if (text.startsWith('ok:')) return [green(text)];
      return [/^(skipping:|failed \(ignored\))/.test(text) ? cyan(text) : text];
    })
    .join('\n')
    .trim();
}

/** Whether a run ended without the output of Ansible, such as when someone stopped it. */
export const isInterrupted = ({ result }: Pick<MasterRun, 'result'>) =>
  !isDict(result) || !result.stdout;

export function formatMasterRun(id: string, { result }: Pick<MasterRun, 'result'>): string {
  if (!isDict(result)) return `${red(clean(id))}:\n    ${red(scalar(result))}`;
  const stdout = typeof result.stdout === 'string' ? result.stdout : '';
  let parsed: unknown;
  try {
    parsed = JSON.parse(stdout);
  } catch {
    parsed = null;
  }
  const playbook = isPlaybookReturn(parsed) ? formatPlaybook(id, parsed) : null;
  // Ansible prints one of these first if it was asked for details.
  const verbose =
    typeof result.stderr === 'string' &&
    /^(No config file found; using defaults|Using .* as config file)$/m.test(clean(result.stderr));
  if (playbook && result.retcode === 0 && !verbose) return playbook;
  const messages = [...(playbook ? [] : linesOf(stdout)), ...linesOf(result.stderr)];
  return [
    playbook ?? `${red(clean(id))}:`,
    ...(playbook && messages.length > 0 ? [''] : []),
    ...messages.map((line) => `    ${verbose ? line : red(line)}`),
  ].join('\n');
}

/** The hosts where a playbook on the master failed or that it couldn't reach, from its recap. */
export function unsuccessfulHosts({ result }: Pick<MasterRun, 'result'>): string[] {
  if (!isDict(result) || typeof result.stdout !== 'string') return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(result.stdout);
  } catch {
    return [];
  }
  if (!isPlaybookReturn(parsed)) return [];
  return Object.entries(parsed.stats)
    .filter(
      ([, stats]) => isDict(stats) && (Number(stats.failures) > 0 || Number(stats.unreachable) > 0)
    )
    .map(([host]) => host)
    .sort();
}
