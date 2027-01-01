import { isDict } from 'src/utils/ansi.ts';

/** What a group may run somewhere. */
export interface SaltRule {
  target: string;
  functions: string[];
}

/** The common name of an LDAP group, which may be given by its distinguished name. */
export const commonName = (group: string) =>
  (/^\s*cn=([^,]+)/i.exec(group)?.[1] ?? group).trim().toLowerCase();

const asList = (value: unknown): unknown[] => (Array.isArray(value) ? value : [value]);

const asText = (value: unknown) => (typeof value === 'string' ? value : JSON.stringify(value));

/**
 * Reads the rules of a group in external_auth: "test.*" holds on all minions, "@runner" stands for
 * all functions of the master of that kind, and { "web*": ["state.*"] } limits them to a target.
 * Targets with the same functions come together, because Salt lists the minions of an LDAP search
 * one by one.
 */
export function readRules(rules: unknown): SaltRule[] {
  const everywhere: string[] = [];
  const others: SaltRule[] = [];
  const targets = new Map<string, { names: string[]; rule: SaltRule }>();
  for (const rule of asList(rules ?? [])) {
    if (typeof rule === 'string' && rule.startsWith('@')) {
      others.push({ target: rule, functions: ['everything'] });
    } else if (typeof rule === 'string' && rule.trim()) {
      everywhere.push(rule);
    } else if (isDict(rule) && Object.keys(rule).length === 1) {
      // Salt ignores rules with several targets.
      const [[target, functions]] = Object.entries(rule);
      const names = asList(functions ?? []).map(asText);
      if (target === '*') {
        everywhere.push(...names);
        continue;
      }
      const key = JSON.stringify([target.startsWith('@'), names]);
      const same = targets.get(key);
      if (!same) {
        const read = { target, functions: names };
        targets.set(key, { names: [target], rule: read });
        others.push(read);
      } else if (!same.names.includes(target)) {
        same.names.push(target);
        same.rule.target = same.names.join(', ');
      }
    }
  }
  return everywhere.length > 0
    ? [{ target: 'All minions', functions: [...new Set(everywhere)] }, ...others]
    : others;
}
