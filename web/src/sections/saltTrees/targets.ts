import type { SaltTree } from 'src/hooks/saltTrees/useSaltTrees.ts';

/** The matchers that Salt has in compound targets, with their prefix. */
export const TARGETS = {
  glob: { prefix: '', label: 'ID or pattern', example: 'web*' },
  list: { prefix: 'L@', label: 'List of IDs', example: 'web1,db1' },
  pcre: { prefix: 'E@', label: 'ID (regular expression)', example: 'web\\d+\\.(dev|qa)\\.loc' },
  grain: { prefix: 'G@', label: 'Grain', example: 'os:Ubuntu' },
  grain_pcre: {
    prefix: 'P@',
    label: 'Grain (regular expression)',
    example: 'os:(RedHat|Fedora|CentOS)',
  },
  pillar: { prefix: 'I@', label: 'Pillar', example: 'role:web' },
  pillar_pcre: { prefix: 'J@', label: 'Pillar (regular expression)', example: 'role:^(web|db)$' },
  ipcidr: { prefix: 'S@', label: 'Subnet or IP address', example: '192.168.1.0/24' },
  nodegroup: { prefix: 'N@', label: 'Nodegroup', example: 'group1' },
  range: { prefix: 'R@', label: 'Range cluster', example: '%foo.bar' },
  compound: { prefix: '', label: 'Compound', example: 'G@os:Ubuntu and not web1' },
} as const;

export type TargetKind = keyof typeof TARGETS;

/** What stands for a space, which would end the matcher. */
const SPACES: Partial<Record<TargetKind, string>> = {
  list: '',
  grain: '?',
  pillar: '?',
  pcre: '\\s',
  grain_pcre: '\\s',
  pillar_pcre: '\\s',
};

/** Turns what was typed into a compound target. Whoever types a prefix or and/or/not knows them. */
export function toTarget(kind: TargetKind, typed: string): string {
  const text = typed.trim().replace(/\s+/g, ' ');
  if (!text || /^(([GPIJLNSER]|[GPIJ].)@|\(|not )/.test(text)) return text;
  const target = TARGETS[kind].prefix + text;
  const space = SPACES[kind];
  if (space === undefined || / (and|or|not) /.test(text)) return target;
  return target.replaceAll(' ', () => space);
}

/** Lists the targets and the names of the inventories. */
export const describeTargets = ({
  minions,
  inventories,
}: Pick<SaltTree, 'minions' | 'inventories'>) =>
  [...minions, ...inventories.map(({ name }) => `inventory ${name}`)].join(', ');
