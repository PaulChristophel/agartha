import { it, expect } from 'vitest';

import { answered, newQuestion, missingAnswer, initialAnswers } from './survey.ts';

const name = { ...newQuestion(), variable: 'name', label: 'Name', required: true };
const count = {
  ...newQuestion(),
  variable: 'count',
  label: 'Count',
  type: 'integer' as const,
  default: 2,
};
const roles = { ...newQuestion(), variable: 'roles', label: 'Roles', type: 'multichoice' as const };

it('starts with stored answers, then defaults', () => {
  expect(initialAnswers([name, count, roles], { name: 'web' })).toEqual({
    name: 'web',
    count: 2,
    roles: [],
  });
});

it('finds required questions without an answer and leaves out empty answers', () => {
  expect(missingAnswer([name, count], { name: '', count: 2 })).toBe(name);
  expect(missingAnswer([name, count], { name: 'a', count: 2 })).toBeNull();
  expect(answered({ name: '', count: 2, roles: [] })).toEqual({ count: 2 });
});
