import { it, expect, describe } from 'vitest';

import { injectsText, readInjectors, injectorsText, EXAMPLE_INJECTORS } from './customTypes.ts';

describe('credential types', () => {
  it('reads and writes injectors', () => {
    const { injectors, error } = readInjectors(EXAMPLE_INJECTORS);
    expect(error).toBe('');
    expect(injectors).toEqual({
      variables: { example_url: '{{ url }}' },
      environment: { EXAMPLE_TOKEN: '{{ token }}' },
      files: { example_config_file: '[example]\ntoken = {{ token }}\n' },
    });
    expect(readInjectors(injectorsText(injectors!)).injectors).toEqual(injectors);
    expect(injectsText(injectors!)).toBe(
      'Sets variables example_url; environment variables EXAMPLE_TOKEN; files, whose paths are in example_config_file.'
    );
  });

  it('explains what is wrong', () => {
    expect(readInjectors('variables:\n  url: {{ url }}').error).toMatch(/in quotes/);
    expect(readInjectors('env:\n  A: "x"').error).toMatch(/env is not/);
  });
});
