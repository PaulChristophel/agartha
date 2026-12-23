import { loadPillar } from 'src/utils/yaml.ts';

import {
  isKwargs,
  hasTarget,
  CLIENT_TYPES,
  BATCH_PATTERN,
  supportsAsync,
  supportsBatch,
  type ClientType,
  type RunCommand,
  combinedFunctions,
} from './command.ts';

const TARGET_OPTIONS: Record<string, string> = {
  '--inventory': 'inventory',
  '-E': 'pcre',
  '--pcre': 'pcre',
  '-L': 'list',
  '--list': 'list',
  '-G': 'grain',
  '--grain': 'grain',
  '-P': 'grain_pcre',
  '--grain-pcre': 'grain_pcre',
  '-I': 'pillar',
  '--pillar': 'pillar',
  '-J': 'pillar_pcre',
  '--pillar-pcre': 'pillar_pcre',
  '-R': 'range',
  '--range': 'range',
  '-C': 'compound',
  '--compound': 'compound',
  '-N': 'nodegroup',
  '--nodegroup': 'nodegroup',
  '-S': 'ipcidr',
  '--ipcidr': 'ipcidr',
};

const VALUE_OPTIONS: Record<string, 'batch' | 'client' | 'timeout'> = {
  '-b': 'batch',
  '--batch': 'batch',
  '--batch-size': 'batch',
  '-t': 'timeout',
  '--timeout': 'timeout',
  '--client': 'client',
};

const PROGRAMS: Record<string, ClientType> = {
  salt: 'local',
  'salt-run': 'runner',
  'salt-ssh': 'ssh',
};

export const CLI_OPTIONS = [
  '--async',
  ...Object.keys(VALUE_OPTIONS),
  ...Object.keys(TARGET_OPTIONS),
].filter((option) => option.startsWith('--'));

/** Splits a command line into words using shell quoting rules. */
export function tokenize(line: string): string[] {
  const tokens: string[] = [];
  let current: string | null = null;
  let quote = '';
  for (let i = 0; i < line.length; i += 1) {
    const char = line[i];
    if (quote) {
      if (char === quote) quote = '';
      else if (char === '\\' && quote === '"' && /["\\]/.test(line[i + 1] ?? '')) {
        i += 1;
        current += line[i];
      } else current += char;
    } else if (char === '"' || char === "'") {
      quote = char;
      current ??= '';
    } else if (char === '\\' && i + 1 < line.length) {
      i += 1;
      current = (current ?? '') + line[i];
    } else if (/\s/.test(char)) {
      if (current !== null) tokens.push(current);
      current = null;
    } else {
      current = (current ?? '') + char;
    }
  }
  if (quote) throw new Error('Unterminated quote.');
  if (current !== null) tokens.push(current);
  return tokens;
}

/** Converts a word to a YAML value as the salt command does, unless that would lose information. */
function yamlify(word: string): unknown {
  if (word.trim() === '' || word.includes('#')) return word;
  try {
    const value = loadPillar(word);
    if (value === null || value === undefined || value instanceof Date) return word;
    // Keep JIDs, which exceed the safe integer range, and versions such as 1.10 intact.
    if (typeof value === 'number' && String(value) !== word) return word;
    return value;
  } catch {
    return word;
  }
}

function parseArguments(words: string[]): Pick<RunCommand, 'args' | 'kwargs'> {
  const args: unknown[] = [];
  const kwargs: Record<string, unknown> = {};
  words.forEach((word) => {
    const match = /^([A-Za-z_][\w.-]*)=(?!=)([\s\S]*)$/.exec(word);
    if (match) kwargs[match[1]] = yamlify(match[2]);
    else args.push(yamlify(word));
  });
  return { args, kwargs };
}

export function parseCommandLine(line: string): RunCommand {
  const [program, ...words] = tokenize(line);
  if (!Object.hasOwn(PROGRAMS, program)) {
    throw new Error(`${program}: command not found. Try: salt '*' test.ping`);
  }

  const command: RunCommand = {
    client: PROGRAMS[program],
    async: false,
    batch: '',
    timeout: '',
    tgt: '',
    tgtType: 'glob',
    fun: '',
    args: [],
    kwargs: {},
  };
  const positional: string[] = [];

  for (let i = 0; i < words.length; i += 1) {
    const word = words[i];
    if (word === '--') {
      positional.push(...words.slice(i + 1));
      break;
    }
    if (!/^-[^\d]/.test(word)) {
      positional.push(word);
      continue;
    }
    const equals = word.startsWith('--') ? word.indexOf('=') : -1;
    const option = equals < 0 ? word : word.slice(0, equals);
    if (option === '--async') {
      command.async = true;
    } else if (Object.hasOwn(TARGET_OPTIONS, option) && equals < 0) {
      command.tgtType = TARGET_OPTIONS[option];
    } else if (Object.hasOwn(VALUE_OPTIONS, option)) {
      if (equals < 0) i += 1;
      const value = equals < 0 ? words[i] : word.slice(equals + 1);
      if (!value) throw new Error(`${option} requires a value.`);
      const name = VALUE_OPTIONS[option];
      if (name === 'client') {
        const [, client, suffix] = /^([a-z]+)(_async)?$/.exec(value) ?? [];
        if (!CLIENT_TYPES.includes(client as ClientType)) {
          throw new Error(`Unknown client "${value}". Use ${CLIENT_TYPES.join(', ')}.`);
        }
        command.client = client as ClientType;
        if (suffix) command.async = true;
      } else {
        if (!(name === 'batch' ? BATCH_PATTERN : /^\d+$/).test(value)) {
          throw new Error(`Invalid value "${value}" for ${option}.`);
        }
        command[name] = value;
      }
    } else {
      throw new Error(`Unsupported option ${option}. Use -- before arguments that start with "-".`);
    }
  }

  if (command.async && !supportsAsync(command.client)) {
    throw new Error(`--async is not supported by the ${command.client} client.`);
  }
  if (command.batch && !supportsBatch(command.client)) {
    throw new Error(`--batch is not supported by the ${command.client} client.`);
  }
  if (hasTarget(command.client)) {
    command.tgt = positional.shift() ?? '';
    if (!command.tgt) throw new Error('A target is required.');
  }
  command.fun = positional.shift() ?? '';
  if (!command.fun) throw new Error('A function is required.');

  const functions = combinedFunctions(command);
  if (functions.length === 0) return { ...command, ...parseArguments(positional) };

  // As with the salt command, a comma on its own separates the arguments of the functions.
  const groups: string[][] = [[]];
  positional.forEach((word) => {
    if (word === ',') groups.push([]);
    else groups[groups.length - 1].push(word);
  });
  if (positional.length > 0 && groups.length !== functions.length) {
    throw new Error('Put " , " between the arguments of each function, even if one has none.');
  }
  command.fun = functions.join(',');
  command.args = functions.map((_name, index) => {
    const { args, kwargs } = parseArguments(groups[index] ?? []);
    return Object.keys(kwargs).length > 0 ? [...args, { __kwarg__: true, ...kwargs }] : args;
  });
  return command;
}

const quoteWord = (word: string) =>
  /^[\w@%+=:,./-]+$/.test(word) ? word : `'${word.replaceAll("'", `'\\''`)}'`;

const stringify = (value: unknown) => (typeof value === 'string' ? value : JSON.stringify(value));

const formatArguments = (args: unknown[], kwargs: Record<string, unknown>): string[] => [
  ...args.map((arg) => quoteWord(stringify(arg))),
  ...Object.entries(kwargs).map(([key, value]) => `${key}=${quoteWord(stringify(value))}`),
];

/** Shows a command as the equivalent command line. */
export function formatCommandLine(command: RunCommand): string {
  const program = Object.keys(PROGRAMS).find((name) => PROGRAMS[name] === command.client);
  const words = program ? [program] : ['salt', `--client=${command.client}`];
  if (command.async && supportsAsync(command.client)) words.push('--async');
  if (command.batch && supportsBatch(command.client)) words.push('-b', command.batch);
  if (hasTarget(command.client)) {
    if (command.timeout) words.push('-t', command.timeout);
    const option = Object.keys(TARGET_OPTIONS).find(
      (name) => TARGET_OPTIONS[name] === command.tgtType
    );
    if (option) words.push(option);
    words.push(quoteWord(command.tgt));
  }
  words.push(quoteWord(command.fun));
  if (combinedFunctions(command).length > 0 && command.args.every(Array.isArray)) {
    const groups = command.args.map((args) =>
      args.flatMap((arg: unknown) => {
        if (!isKwargs(arg)) return formatArguments([arg], {});
        const { __kwarg__: _marker, ...kwargs } = arg;
        return formatArguments([], kwargs);
      })
    );
    if (groups.some((group) => group.length > 0)) {
      groups.forEach((group, index) => words.push(...(index > 0 ? [','] : []), ...group));
    }
    return words.join(' ');
  }
  return [...words, ...formatArguments(command.args, command.kwargs)].join(' ');
}

/** Returns the candidates for the last word of a line, and the part of it already typed. */
export function completeWord(
  line: string,
  minions: string[],
  functions: string[]
): { word: string; candidates: string[] } {
  const word = /\S*$/.exec(line)?.[0] ?? '';
  const isFirst = line.trimStart() === word;
  let pool = [...minions, ...functions];
  if (isFirst) pool = Object.keys(PROGRAMS);
  else if (word.startsWith('-')) pool = CLI_OPTIONS;
  else if (!word) return { word, candidates: [] };
  return { word, candidates: [...new Set(pool)].filter((item) => item.startsWith(word)).sort() };
}
