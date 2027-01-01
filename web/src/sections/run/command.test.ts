import { it, expect, describe } from 'vitest';

import { completeWord, parseCommandLine, formatCommandLine } from './cli.ts';
import { buildPayload, parseFormKwargs, scheduleCommand, type RunCommand } from './command.ts';

const command: RunCommand = {
  client: 'local',
  async: false,
  batch: '',
  timeout: '',
  tgt: '*',
  tgtType: 'glob',
  fun: 'test.ping',
  args: [],
  kwargs: {},
};

describe('buildPayload', () => {
  it.each([
    [false, '', 'local'],
    [true, '', 'local_async'],
    [false, '10%', 'local_batch'],
    // local_async would ignore the batch size and run on every minion at once.
    [true, '10%', 'local_batch'],
  ])('maps async=%s batch=%s to %s', (async, batch, client) => {
    const payload = buildPayload({ ...command, async, batch });
    expect(payload.client).toBe(client);
    expect(payload.batch).toBe(batch || undefined);
  });

  it('gives a batch a longer timeout unless one is set', () => {
    expect(buildPayload({ ...command, batch: '2' }).timeout).toBe(30);
    expect(buildPayload({ ...command, batch: '2', timeout: '9' }).timeout).toBe(9);
    expect(buildPayload(command).timeout).toBeUndefined();
  });

  it('targets asynchronous jobs and drops options the client does not support', () => {
    expect(buildPayload({ ...command, async: true, tgt: 'a, b', tgtType: 'list' })).toEqual({
      client: 'local_async',
      fun: 'test.ping',
      tgt: ['a', 'b'],
      tgt_type: 'list',
    });
    expect(
      buildPayload({ ...command, client: 'runner', async: true, batch: '5', timeout: '9' })
    ).toEqual({ client: 'runner_async', fun: 'test.ping' });
    expect(buildPayload({ ...command, client: 'ssh', async: true }).client).toBe('ssh');
  });

  it('sends both argument keys to the runner client', () => {
    expect(buildPayload({ ...command, client: 'runner', args: ['x'] })).toEqual({
      client: 'runner',
      fun: 'test.ping',
      arg: ['x'],
      kwarg: {},
    });
  });
});

it('keeps equals signs in keyword values and rejects missing ones', () => {
  expect(parseFormKwargs('name=a=b, test=True')).toEqual({ name: 'a=b', test: 'True' });
  expect(() => parseFormKwargs('oops')).toThrow('key=value');
});

it('wraps a command in schedule.add', () => {
  const scheduled = scheduleCommand(
    { ...command, async: true, batch: '1', fun: 'cmd.run', args: ['date'], kwargs: { cwd: '/' } },
    { name: 'job1', type: 'once', once: '2026-12-20T08:00', cron: '' }
  );
  expect(buildPayload(scheduled)).toEqual({
    client: 'local',
    tgt: '*',
    tgt_type: 'glob',
    fun: 'schedule.add',
    arg: ['job1'],
    kwarg: {
      function: 'cmd.run',
      job_args: ['date'],
      job_kwargs: { cwd: '/' },
      once: '2026-12-20T08:00:00',
    },
  });
});

describe('command line', () => {
  it('parses options, quoting and YAML values', () => {
    expect(
      parseCommandLine(
        `salt --async -b 25% -t 30 -G 'os:Red Hat' state.apply web test=True pillar='{"a": [1]}'`
      )
    ).toEqual({
      client: 'local',
      async: true,
      batch: '25%',
      timeout: '30',
      tgt: 'os:Red Hat',
      tgtType: 'grain',
      fun: 'state.apply',
      args: ['web'],
      kwargs: { test: true, pillar: { a: [1] } },
    });
  });

  it('supports other clients and keeps job IDs exact', () => {
    expect(parseCommandLine('salt --client=wheel key.list_all')).toMatchObject({
      client: 'wheel',
      fun: 'key.list_all',
      tgt: '',
    });
    expect(parseCommandLine('salt-run jobs.lookup_jid 20261219082548123456').args).toEqual([
      '20261219082548123456',
    ]);
  });

  it.each([
    ['ls', 'command not found'],
    ["salt '*", 'Unterminated quote'],
    ["salt '*'", 'function is required'],
    ["salt -b x '*' test.ping", 'Invalid value'],
    ["salt --nope '*' test.ping", 'Unsupported option'],
    ['salt-run -b 5 jobs.active', 'not supported'],
  ])('rejects %s', (line, message) => {
    expect(() => parseCommandLine(line)).toThrow(message);
  });

  it('formats a command that parses back to itself', () => {
    const original: RunCommand = {
      ...command,
      async: true,
      batch: '2',
      tgtType: 'compound',
      tgt: 'G@os:Debian and web*',
      fun: 'cmd.run',
      args: ["echo 'hi'"],
      kwargs: { env: { A: 'b' } },
    };
    expect(parseCommandLine(formatCommandLine(original))).toEqual(original);
  });

  it('runs several functions in one command', () => {
    const line = "salt 'web*' state.sls,cmd.run gtad test=true , 'echo hi'";
    const parsed = parseCommandLine(line);
    expect(parsed.args).toEqual([['gtad', { __kwarg__: true, test: true }], ['echo hi']]);
    expect(formatCommandLine(parsed)).toBe(line);
    expect(buildPayload(parsed)).toEqual({
      client: 'local',
      tgt: 'web*',
      tgt_type: 'glob',
      fun: ['state.sls', 'cmd.run'],
      arg: [['gtad', { __kwarg__: true, test: true }], ['echo hi']],
    });
  });

  it('gives each of several functions a list, even without arguments', () => {
    const parsed = parseCommandLine('salt web1 test.ping,test.version');
    expect(formatCommandLine(parsed)).toBe('salt web1 test.ping,test.version');
    expect(buildPayload(parsed)).toMatchObject({ arg: [[], []] });
    expect(buildPayload({ ...command, fun: 'test.ping,test.version' })).toMatchObject({
      fun: ['test.ping', 'test.version'],
      arg: [[], []],
    });
  });

  it('asks which function the arguments are for', () => {
    expect(() => parseCommandLine('salt web1 state.sls,cmd.run gtad')).toThrow('between');
    expect(() => buildPayload({ ...command, fun: 'state.sls,cmd.run', args: ['gtad'] })).toThrow(
      'use the CLI'
    );
  });

  it('completes the last word', () => {
    const complete = (line: string) =>
      completeWord(line, ['web1', 'web2'], ['test.ping', 'test.version']).candidates;
    expect(complete('salt w')).toEqual(['web1', 'web2']);
    expect(complete('salt web1 test.p')).toEqual(['test.ping']);
    expect(complete('salt --ba')).toEqual(['--batch', '--batch-size']);
    expect(complete('salt-r')).toEqual(['salt-run']);
  });
});
