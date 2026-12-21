import { isDict } from 'src/utils/ansi.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { parsePillar } from '../run/command.ts';

export type Variables = Record<string, unknown>;

/** Shows variables as text that can be edited. */
export const variablesText = (variables: Variables = {}) =>
  Object.keys(variables).length > 0 ? JSON.stringify(variables, null, 2) : '';

export function readVariables(text: string): { variables: Variables; error: string } {
  try {
    const value: unknown = parsePillar(text) ?? {};
    if (isDict(value)) return { variables: value, error: '' };
    return { variables: {}, error: 'Variables must be written as name: value.' };
  } catch (error) {
    return { variables: {}, error: errorMessage(error) };
  }
}
