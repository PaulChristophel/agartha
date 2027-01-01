/**
 * Formats Salt returns like the `salt` command does, as text with ANSI colors. The layouts follow
 * Salt's nested and highstate outputters (salt/output/nested.py and salt/output/highstate.py).
 */

import {
  masterRunOf,
  formatPlaybook,
  formatMasterRun,
  isPlaybookReturn,
} from './playbookOutput.ts';
import {
  ESC,
  red,
  cyan,
  clean,
  green,
  isDict,
  scalar,
  lightRed,
  type Dict,
  lightYellow,
} from './ansi.ts';

export { red, clean, isDict, scalar, lightYellow };

function nestedLines(value: unknown, indent: number, prefix: string, out: string[]): string[] {
  const pad = ' '.repeat(indent);
  if (value === '') return out; // Salt prints nothing for an empty string
  if (typeof value === 'string') {
    clean(value)
      .replace(/\n$/, '')
      .split('\n')
      .forEach((line, index) => {
        out.push(pad + green((index === 0 ? prefix : ' '.repeat(prefix.length)) + line));
      });
  } else if (Array.isArray(value)) {
    value.forEach((item) => {
      if (Array.isArray(item) || isDict(item)) {
        out.push(pad + green('|_'));
        nestedLines(item, indent + 2, Array.isArray(item) ? '- ' : '', out);
      } else {
        nestedLines(item, indent, '- ', out);
      }
    });
  } else if (isDict(value)) {
    if (indent) out.push(pad + cyan('----------'));
    Object.keys(value)
      .sort()
      .forEach((key) => {
        out.push(`${pad}${cyan(prefix + clean(key))}:`);
        nestedLines(value[key], indent + 4, '', out);
      });
  } else {
    out.push(pad + lightYellow(prefix + scalar(value)));
  }
  return out;
}

export const formatNested = (value: unknown, indent = 0) =>
  nestedLines(value, indent, '', []).join('\n');

/** True for the return of a state run: states keyed as module_|-id_|-name_|-function. */
export const isStateReturn = (value: unknown): value is Record<string, Dict> =>
  isDict(value) &&
  Object.keys(value).length > 0 &&
  Object.entries(value).every(
    ([key, state]) => key.split('_|-').length === 4 && isDict(state) && 'result' in state
  );

const indentLines = (text: string, indent: number) =>
  text
    .split('\n')
    .map((line) => ' '.repeat(indent) + line)
    .join('\n');

function formatChanges(changes: unknown): string {
  if (!isDict(changes)) return changes ? `Invalid Changes data: ${scalar(changes)}` : '';
  if (Object.keys(changes).length === 0) return '';
  // Orchestrations nest the state runs that they started.
  if (changes.out === 'highstate' && isDict(changes.ret)) {
    const hosts = Object.entries(changes.ret).map(([id, value]) => formatMinion(id, value, true));
    return `\n${indentLines(hosts.join('\n'), 14)}`;
  }
  return `\n${formatNested(changes, 14)}`;
}

/** Formats one state of a state run, given its module_|-id_|-name_|-function key. */
export function formatState(key: string, state: Dict): string {
  const lines: string[] = [];
  const [module, stateId = key, name = stateId, fun = ''] = key.split('_|-');
  const changes = formatChanges(state.changes);
  let stateColor = changes ? cyan : green;
  if (state.result === false) stateColor = red;
  else if (state.result === null) stateColor = lightYellow;

  const field = (label: string, value: string) =>
    lines.push(`    ${stateColor(`${label.padStart(8)}: ${value}`)}`);
  lines.push(stateColor('----------'));
  field('ID', clean(stateId));
  field('Function', clean(`${module}.${fun}`));
  if (stateId !== name) field('Name', clean(name));
  field('Result', scalar(state.result));
  // Color each line by itself, since the results panel and the console render line by line.
  scalar(state.comment ?? '')
    .trim()
    .split('\n')
    .forEach((line, index) => {
      if (index === 0) field('Comment', line);
      else lines.push(`${' '.repeat(14)}${stateColor(line)}`);
    });
  if ('start_time' in state) {
    field('Started', scalar(state.start_time));
    field('Duration', `${scalar(state.duration ?? '').replace(/ ms$/, '')} ms`);
  }
  lines.push(`     ${stateColor('Changes:')}   ${changes}`);
  if (Array.isArray(state.warnings) && state.warnings.length > 0) {
    const warnings = state.warnings.map(scalar).join('\n').split('\n');
    warnings.forEach((line, index) =>
      lines.push(
        `${index === 0 ? '    ' : ' '.repeat(14)}${lightRed(index === 0 ? `Warnings: ${line}` : line)}`
      )
    );
  }
  return lines.join('\n');
}

function formatHighstate(id: string, states: Record<string, Dict>): string {
  const lines: string[] = [];
  const counts = { succeeded: 0, unchanged: 0, changed: 0, failed: 0, warnings: 0 };
  let serialDuration = 0;
  let parallelDuration = 0;
  let idColor = green;

  const ordered = Object.entries(states).sort(
    ([, a], [, b]) => Number(a.__run_num__ ?? 0) - Number(b.__run_num__ ?? 0)
  );
  ordered.forEach(([key, state]) => {
    if (formatChanges(state.changes)) counts.changed += 1;
    if (state.result === false) {
      counts.failed += 1;
      idColor = red;
    } else {
      counts.succeeded += 1;
      if (state.result === null) {
        counts.unchanged += 1;
        if (idColor !== red) idColor = lightYellow;
      }
    }

    const duration = parseFloat(String(state.duration ?? '')) || 0;
    if ('__parallel__' in state) parallelDuration = Math.max(parallelDuration, duration);
    else serialDuration += duration;

    if (Array.isArray(state.warnings) && state.warnings.length > 0) counts.warnings += 1;
    lines.push(formatState(key, state));
  });

  const total = ordered.length;
  const countWidth = Math.max(
    ...[counts.succeeded, counts.failed, counts.warnings].map((count) => String(count).length)
  );
  const width = 'Succeeded'.length + countWidth + 2;
  const count = (label: string, value: number) =>
    `${label}: ${String(value).padStart(width - label.length - 2)}`;
  const details = [
    ...(counts.unchanged ? [lightYellow(`unchanged=${counts.unchanged}`)] : []),
    ...(counts.changed ? [green(`changed=${counts.changed}`)] : []),
  ];
  const duration = serialDuration + parallelDuration;
  const inSeconds = duration > 999;

  return [
    `${idColor(clean(id))}:`,
    ...lines,
    '',
    cyan(`Summary for ${clean(id)}`),
    cyan('-'.repeat(width)),
    green(count('Succeeded', counts.succeeded)) +
      (details.length > 0 ? ` (${details.join(', ')})` : ''),
    (counts.failed ? red : cyan)(count('Failed', counts.failed)),
    ...(counts.warnings ? [lightRed(count('Warnings', counts.warnings))] : []),
    cyan('-'.repeat(width)),
    cyan(`Total states run: ${String(total).padStart(width - 7)}`),
    cyan(
      `Total run time: ${(inSeconds ? duration / 1000 : duration).toFixed(3).padStart(width - 5)} ${inSeconds ? 's' : 'ms'}`
    ),
  ].join('\n');
}

/** Formats what one minion returned. */
export function formatMinion(id: string, value: unknown, isStateRun: boolean): string {
  if (isStateReturn(value)) return formatHighstate(id, value);
  if (isPlaybookReturn(value)) return formatPlaybook(id, value);
  const masterRun = masterRunOf(value);
  if (masterRun) return formatMasterRun(id, masterRun);
  if (isStateRun && Array.isArray(value)) {
    return [
      `${lightRed(clean(id))}:`,
      `    ${lightRed('Data failed to compile:')}`,
      ...value.flatMap((item) => [
        lightRed('----------'),
        ...scalar(item)
          .split('\n')
          .map((line) => `    ${lightRed(line)}`),
      ]),
    ].join('\n');
  }
  return formatNested({ [id]: value });
}

const STATE_RUN =
  /^state\.(apply|highstate|sls|sls_id|single|template|template_str|top|high|low|test)$/;

export const isStateFunction = (fun: unknown) => typeof fun === 'string' && STATE_RUN.test(fun);

/**
 * Takes what a host returned out of the answer of salt-ssh, which wraps it in its job data. If the
 * host couldn't be reached or didn't understand the command, the answer tells why instead.
 */
export function unwrapSsh(answer: unknown): unknown {
  if (!isDict(answer)) return answer;
  if ('return' in answer) return answer.return;
  if (typeof answer._error !== 'string') return answer;
  return [answer.stderr, answer.stdout].find(Boolean) ?? answer._error;
}

/**
 * Whether salt-ssh stored a return. Unlike minions, it stores the return code only inside of the
 * answer of the host.
 */
const isSshReturn = (stored: Record<string, unknown>) =>
  !('retcode' in stored) &&
  !('success' in stored) &&
  isDict(stored.return) &&
  ('_error' in stored.return ||
    ('return' in stored.return && !/^(runner|wheel)\./.test(String(stored.fun))));

/**
 * Formats a stored return or event. Those that hold what a minion returned show the job's details
 * first and then the return, as the salt command would print it.
 */
export function formatPayload(payload: unknown): string {
  if (!isDict(payload) || !('return' in payload) || typeof payload.id !== 'string') {
    return formatNested(payload);
  }
  const { return: stored, ...details } = payload;
  const returned = isSshReturn(payload) ? unwrapSsh(stored) : stored;
  return `${formatNested(details)}\n\n${formatMinion(payload.id, returned, isStateFunction(payload.fun))}`;
}

export interface AnsiSegment {
  text: string;
  color?: string;
}

// The same colors as the terminal in the CLI tab.
export const ANSI_COLORS: Record<string, string> = {
  '0;31': '#f14c4c',
  '0;32': '#23d18b',
  '0;36': '#29b8db',
  '0;1;31': '#ff7b72',
  '0;1;33': '#e5e510',
};

/** Splits formatted output into colored segments, for display outside of a terminal. */
export function parseAnsi(text: string): AnsiSegment[] {
  const segments: AnsiSegment[] = [];
  // With a capture group, split alternates between text and color codes.
  const parts = text.split(new RegExp(`${ESC}\\[([0-9;]*)m`));
  for (let i = 0; i < parts.length; i += 2) {
    if (parts[i]) segments.push({ text: parts[i], color: ANSI_COLORS[parts[i - 1]] });
  }
  return segments;
}
