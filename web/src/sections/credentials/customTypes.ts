import type { CredentialField, CredentialInjectors } from 'src/hooks/credentials/useCredentials.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { parsePillar } from '../run/command.ts';

/** Tells users of a custom type what its credentials set. */
export function injectsText({ variables, environment, files }: CredentialInjectors): string {
  const parts = [
    Object.keys(variables).length > 0 && `variables ${Object.keys(variables).sort().join(', ')}`,
    Object.keys(environment).length > 0 &&
      `environment variables ${Object.keys(environment).sort().join(', ')}`,
    Object.keys(files).length > 0 &&
      `files, whose paths are in ${Object.keys(files).sort().join(', ')}`,
  ].filter(Boolean);
  return parts.length > 0 ? `Sets ${parts.join('; ')}.` : '';
}

export const EXAMPLE_INJECTORS = `variables:
  example_url: "{{ url }}"
environment:
  EXAMPLE_TOKEN: "{{ token }}"
files:
  example_config_file: |
    [example]
    token = {{ token }}`;

const KEYS = ['variables', 'environment', 'files'] as const;

/** Writes injectors as YAML for the editor. */
export function injectorsText(injectors: CredentialInjectors): string {
  return KEYS.filter((key) => Object.keys(injectors[key] ?? {}).length > 0)
    .map((key) =>
      [
        `${key}:`,
        ...Object.entries(injectors[key])
          .sort(([a], [b]) => a.localeCompare(b))
          .map(([name, template]) =>
            template.includes('\n')
              ? `  ${name}: |\n${template
                  .replace(/\n$/, '')
                  .split('\n')
                  .map((line) => `    ${line}`)
                  .join('\n')}`
              : `  ${name}: ${JSON.stringify(template)}`
          ),
      ].join('\n')
    )
    .join('\n');
}

/** Reads injectors written as YAML or JSON. */
export function readInjectors(text: string): { injectors?: CredentialInjectors; error: string } {
  let value: unknown;
  try {
    value = parsePillar(text);
  } catch (error) {
    return { error: errorMessage(error) };
  }
  if (!isDict(value))
    return { error: 'Write variables, environment and files, as in the example.' };
  const injectors: CredentialInjectors = { variables: {}, environment: {}, files: {} };
  for (const [key, part] of Object.entries(value)) {
    if (!(KEYS as readonly string[]).includes(key)) {
      return { error: `${key} is not variables, environment or files.` };
    }
    if (part === null) continue;
    if (!isDict(part) || !Object.values(part).every((item) => typeof item === 'string')) {
      return {
        error: `Under ${key}, give each name a template in quotes, such as "{{ token }}".`,
      };
    }
    injectors[key as (typeof KEYS)[number]] = part as Record<string, string>;
  }
  return { injectors, error: '' };
}

export const newField = (): CredentialField => ({
  id: '',
  label: '',
  help: '',
  secret: true,
  multiline: false,
  optional: false,
});
