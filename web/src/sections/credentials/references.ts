import type { CredentialKind } from 'src/hooks/credentials/useCredentials.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { parsePillar } from '../run/command.ts';

/** What a kind of credential needs from a secret store. Secret variables have names of their own. */
export function partsOf(kind: CredentialKind): { part: string; label: string }[] {
  switch (kind) {
    case 'vault_password':
      return [{ part: 'password', label: 'Vault password' }];
    case 'ssh_key':
      return [{ part: 'private_key', label: 'Private key' }];
    case 'git_token':
      return [{ part: 'token', label: 'Token' }];
    case 'device_login':
      return [
        { part: 'password', label: 'Password' },
        { part: 'become_password', label: 'Password for sudo (if different)' },
      ];
    default:
      return [];
  }
}

export const referencesText = (references: Record<string, string> = {}) =>
  Object.entries(references)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([name, reference]) => `${name}: ${reference}`)
    .join('\n');

/** Reads references for variables, one "name: reference" per line. */
export function readReferences(text: string): {
  references: Record<string, string>;
  error: string;
} {
  try {
    const value: unknown = parsePillar(text);
    if (isDict(value) && Object.values(value).every((item) => typeof item === 'string')) {
      return { references: value as Record<string, string>, error: '' };
    }
    return { references: {}, error: 'Write the variables as name: reference, one per line.' };
  } catch (error) {
    return { references: {}, error: errorMessage(error) };
  }
}
