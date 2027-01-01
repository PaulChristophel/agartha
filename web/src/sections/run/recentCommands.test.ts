import { it, expect, beforeEach } from 'vitest';

import { sessionStore } from 'src/api/session.ts';

import { recentCommands, rememberCommand } from './recentCommands.ts';

const signIn = (username: string) => sessionStore.setAuthenticated({ username } as never);

beforeEach(() => {
  sessionStorage.clear();
  signIn('ann');
});

it('keeps each command once, the latest last', () => {
  ['a', 'b', 'a'].forEach((line) => rememberCommand(line));
  expect(recentCommands().map(({ line }) => line)).toEqual(['b', 'a']);
  for (let i = 0; i < 60; i += 1) rememberCommand(`salt '*' test.echo ${i}`);
  expect(recentCommands()).toHaveLength(50);
});

it('leaves out commands with secrets', () => {
  rememberCommand("salt '*' shadow.set_password root abc");
  rememberCommand("salt '*' cmd.run 'login --token abc'");
  expect(recentCommands()).toEqual([]);
});

it('does not show them to the next user', () => {
  rememberCommand("salt '*' test.ping");
  signIn('bob');
  expect(recentCommands()).toEqual([]);
});
