import { INVENTORY } from 'src/hooks/inventories/useInventories.ts';

import type { Preferences } from 'src/api/preferences.ts';

import { formatCommandLine } from './cli.ts';
import { storeLongTarget, restoreLongTarget } from './longTarget.ts';
import {
  TARGET_TYPES,
  CLIENT_TYPES,
  supportsTest,
  BATCH_PATTERN,
  parseFormArgs,
  type ClientType,
  type RunCommand,
  parseFormKwargs,
} from './command.ts';

export interface FormState {
  client: ClientType;
  async: boolean;
  batch: string;
  timeout: string;
  tgt: string;
  tgtType: string;
  fun: string;
  args: string;
  kwargs: string;
  pillar: string;
  pillarVisible: boolean;
  /** Only shows what would change, if the function can do that. */
  test: boolean;
}

/** Reads the form from the address. The defaults fill in only what a new command leaves open. */
export const readForm = (
  defaults?: Pick<Preferences, 'target' | 'target_type' | 'timeout'>
): FormState => {
  const params = new URLSearchParams(window.location.search);
  restoreLongTarget(params);
  const client = params.get('client') as ClientType;
  const isNew = !params.has('fun');
  const tgtType =
    params.get('tgt_type') ?? ((isNew && !params.has('tgt') && defaults?.target_type) || '');
  const batch = params.get('batch') ?? '';
  return {
    client: CLIENT_TYPES.includes(client) ? client : 'local',
    async: params.get('async') === 'true',
    batch: BATCH_PATTERN.test(batch) ? batch : '',
    timeout: params.get('timeout') ?? ((isNew && defaults?.timeout) || '').toString(),
    tgt: params.get('tgt') ?? ((isNew && defaults?.target) || ''),
    tgtType: [INVENTORY, ...TARGET_TYPES].includes(tgtType) ? tgtType : 'glob',
    fun: params.get('fun') ?? '',
    args: params.get('args') ?? '',
    kwargs: params.get('kwargs') ?? '',
    pillar: params.get('pillar') ?? '',
    pillarVisible: params.has('pillar'),
    // A link must say so to change something right away.
    test: params.get('test') !== 'false',
  };
};

/** The query parameters that fill in the form. */
const formParams = (form: FormState): Record<string, string> => ({
  client: form.client === 'local' ? '' : form.client,
  async: form.async ? 'true' : '',
  batch: form.batch,
  timeout: form.timeout,
  tgt: form.tgt,
  tgt_type: form.tgtType === 'glob' ? '' : form.tgtType,
  fun: form.fun,
  args: form.args,
  kwargs: form.kwargs,
  pillar: form.pillarVisible ? form.pillar : '',
  test: supportsTest(form) && !form.test ? 'false' : '',
});

export const writeForm = (form: FormState) => {
  const params = new URLSearchParams(window.location.search);
  Object.entries(formParams(form)).forEach(([key, value]) => {
    if (value) params.set(key, value);
    else params.delete(key);
  });
  storeLongTarget(params);
  const search = params.toString();
  window.history.replaceState(
    window.history.state,
    '',
    `${window.location.pathname}${search ? `?${search}` : ''}`
  );
};

const isSame = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** Converts a command to the form, or to null when the form can't show its arguments exactly. */
function toForm(command: RunCommand): FormState | null {
  const { pillar, ...kwargs } = command.kwargs;
  const testable = supportsTest(command);
  const test = testable && kwargs.test === true;
  if (test) delete kwargs.test;
  const form: FormState = {
    client: command.client,
    async: command.async,
    batch: command.batch,
    timeout: command.timeout,
    tgt: command.tgt,
    tgtType: command.tgtType || 'glob',
    fun: command.fun,
    args: command.args.join(','),
    kwargs: Object.entries(kwargs)
      .map(([key, value]) => `${key}=${String(value)}`)
      .join(','),
    pillar: pillar === undefined ? '' : JSON.stringify(pillar, null, 2),
    pillarVisible: pillar !== undefined,
    // Unlike a new command, one that ran for real is shown as such.
    test: test || !testable,
  };
  const exact =
    (pillar === undefined || (typeof pillar === 'object' && pillar !== null)) &&
    isSame(parseFormArgs(form.args), command.args) &&
    isSame(parseFormKwargs(form.kwargs), kwargs);
  return exact ? form : null;
}

/** Links to the Run page with the form filled in. */
export function formPath(form: FormState): string {
  const params = new URLSearchParams();
  Object.entries(formParams(form)).forEach(([key, value]) => {
    if (value) params.set(key, value);
  });
  return `/run?${params.toString()}`;
}

/** Links to the Run page with the command filled in, ready to check and run. */
export function runPath(command: RunCommand): string {
  let form: FormState | null = null;
  try {
    form = toForm(command);
  } catch {
    // The command line can show what the form can't.
  }
  if (form) return formPath(form);
  return `/run?${new URLSearchParams({ cli: formatCommandLine(command) }).toString()}`;
}
