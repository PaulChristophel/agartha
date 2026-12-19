import { loadPillar } from 'src/utils/yaml.ts';

export type ClientType = 'local' | 'runner' | 'ssh' | 'wheel';

export const CLIENT_TYPES: ClientType[] = ['local', 'runner', 'ssh', 'wheel'];

export const TARGET_TYPES = [
  'glob',
  'pcre',
  'list',
  'grain',
  'grain_pcre',
  'pillar',
  'pillar_pcre',
  'range',
  'compound',
  'nodegroup',
  'ipcidr',
];

export const BATCH_PATTERN = /^\d+%?$/;

export interface RunCommand {
  client: ClientType;
  async: boolean;
  batch: string;
  timeout: string;
  tgt: string;
  tgtType: string;
  fun: string;
  args: unknown[];
  kwargs: Record<string, unknown>;
}

export const hasTarget = (client: ClientType) => client === 'local' || client === 'ssh';
export const supportsAsync = (client: ClientType) => client !== 'ssh';
export const supportsBatch = (client: ClientType) => client === 'local';

/**
 * Salt's default of 5 seconds can make a batch give up on slow minions and leave their results out.
 */
export const BATCH_TIMEOUT = '30';

/**
 * Salt 3008 can run a batch asynchronously, but only through the `salt` command line. Over salt-api,
 * local_async accepts and then ignores `batch`, which would publish to every target at once. A batch
 * therefore always uses local_batch, and the page waits for it in the background.
 */
export const isBackgroundBatch = (command: Pick<RunCommand, 'client' | 'async' | 'batch'>) =>
  supportsBatch(command.client) && command.async && command.batch !== '';

export function buildPayload(command: RunCommand): Record<string, unknown> {
  const batch = supportsBatch(command.client) ? command.batch : '';
  const suffix = command.async && supportsAsync(command.client) ? '_async' : '';
  const client = batch !== '' ? 'local_batch' : `${command.client}${suffix}`;

  const payload: Record<string, unknown> = { client, fun: command.fun };
  if (batch !== '') payload.batch = batch;

  const targeted = hasTarget(command.client);
  if (targeted) {
    payload.tgt =
      command.tgtType === 'list'
        ? command.tgt
            .split(',')
            .map((id) => id.trim())
            .filter(Boolean)
        : command.tgt;
    payload.tgt_type = command.tgtType;

    const timeout = parseInt(command.timeout || (batch !== '' ? BATCH_TIMEOUT : ''), 10);
    if (!Number.isNaN(timeout)) payload.timeout = timeout;
  }

  const hasArgs = command.args.length > 0;
  const hasKwargs = Object.keys(command.kwargs).length > 0;
  // The runner and wheel clients only honor positional arguments when both keys are present.
  if (hasArgs || (!targeted && hasKwargs)) payload.arg = command.args;
  if (hasKwargs || (!targeted && hasArgs)) payload.kwarg = command.kwargs;

  return payload;
}

/** Parses the comma-separated arguments field of the form. */
export const parseFormArgs = (value: string): string[] => (value.trim() ? value.split(',') : []);

/** Parses the comma-separated key=value field of the form. */
export function parseFormKwargs(value: string): Record<string, unknown> {
  const kwargs: Record<string, unknown> = {};
  if (!value.trim()) return kwargs;
  value.split(',').forEach((pair) => {
    const separator = pair.indexOf('=');
    if (separator < 1) {
      throw new Error(`Keyword argument "${pair.trim()}" must look like key=value.`);
    }
    kwargs[pair.slice(0, separator).trim()] = pair.slice(separator + 1).trim();
  });
  return kwargs;
}

export function parsePillar(value: string): unknown {
  const source = value.trim();
  return source.startsWith('{') || source.startsWith('[') ? JSON.parse(source) : loadPillar(value);
}

export interface Schedule {
  name: string;
  type: 'once' | 'recurring';
  once: string;
  cron: string;
}

/** Wraps a command in schedule.add, so that the targeted minions run it later or repeatedly. */
export function scheduleCommand(command: RunCommand, schedule: Schedule): RunCommand {
  const kwargs: Record<string, unknown> = { function: command.fun };
  if (command.args.length > 0) kwargs.job_args = command.args;
  if (Object.keys(command.kwargs).length > 0) kwargs.job_kwargs = command.kwargs;
  if (schedule.type === 'once') {
    // datetime-local inputs omit the seconds that Salt's default once_fmt requires.
    kwargs.once = schedule.once.length === 16 ? `${schedule.once}:00` : schedule.once;
  } else {
    kwargs.cron = schedule.cron.trim();
  }
  return {
    ...command,
    async: false,
    batch: '',
    timeout: '',
    fun: 'schedule.add',
    args: [schedule.name.trim()],
    kwargs,
  };
}
