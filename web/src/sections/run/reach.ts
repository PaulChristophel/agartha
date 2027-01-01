import { resolveInventory } from 'src/hooks/inventories/useInventories.ts';

import { apiClient } from 'src/api/client.ts';

import { hasTarget, type RunCommand, combinedFunctions } from './command.ts';

/** A command that would reach more minions than this asks first. */
export const MANY_MINIONS = 50;

/** How many minions a command would reach, as far as Agartha knows. */
export interface Reach {
  /** Null if only Salt can tell. */
  matched: number | null;
  /** All minions, or null if they couldn't be counted. */
  total: number | null;
}

/** Functions that only read, so running them everywhere does no harm. */
const HARMLESS = new RegExp(
  `^(${[
    'test\\.\\w+',
    'sys\\.\\w+',
    'grains\\.(get|item|items|ls|has_value|fetch|equals)',
    'pillar\\.(get|item|items|ls|keys|raw|fetch)',
    'status\\.\\w+',
    'disk\\.(usage|inodeusage|percent)',
    'network\\.(interfaces|ip_addrs6?|ipaddrs6?|ping|netstat|hw_addr|routes)',
    'pkg\\.(version|list_pkgs|list_upgrades|latest_version|info_installed)',
    'service\\.(status|get_all|get_enabled|get_running|available|enabled)',
    'state\\.show_\\w+',
    'saltutil\\.(is_running|running|find_job|refresh_\\w+|sync_\\w+)',
  ].join('|')})$`
);

const isHarmless = (command: RunCommand) => {
  const functions = combinedFunctions(command);
  return (functions.length > 0 ? functions : [command.fun]).every((fun) => HARMLESS.test(fun));
};

/** A single minion or a short list needs no counting. */
function countedByName({ tgt, tgtType }: RunCommand): number | null {
  if (tgtType === 'list') return tgt.split(',').filter((id) => id.trim()).length;
  return tgtType === 'glob' && !/[*?[]/.test(tgt) ? 1 : null;
}

export async function findReach(given: RunCommand): Promise<Reach> {
  const command = await resolveInventory(given);
  const named = countedByName(command);
  if (named !== null) return { matched: named, total: null };
  // The minions of salt-ssh are in its roster, which Agartha doesn't count.
  if (command.client === 'ssh') return { matched: null, total: null };
  try {
    const { data } = await apiClient.get<Partial<Reach>>('/api/v1/salt_minion/targets/count', {
      params: { tgt: command.tgt, tgt_type: command.tgtType },
      timeout: 5000,
    });
    return { matched: data.matched ?? null, total: data.total ?? null };
  } catch {
    // Not knowing must not keep anyone from running a command.
    return { matched: null, total: null };
  }
}

/** Finds out what to ask before a command runs, or null if it can run right away. */
export async function reachToConfirm(command: RunCommand): Promise<Reach | null> {
  if (!hasTarget(command.client) || command.kwargs.test === true || isHarmless(command))
    return null;
  const reach = await findReach(command);
  const { matched, total } = reach;
  if (matched === null) return reach;
  return matched > MANY_MINIONS || (matched > 1 && matched === total) ? reach : null;
}

/** The Minions page can hand over a list of hundreds of minions. */
export const shorten = (target: string) =>
  target.length > 200 ? `${target.slice(0, 200)}…` : target;

/** Such as "all 340 minions" or "about 48 of 340 minions". */
export function describeReach({ matched, total }: Reach): string {
  if (matched === null) {
    return total === null
      ? 'an unknown number of minions'
      : `an unknown number of the ${total} minions`;
  }
  if (matched === 1) return '1 minion';
  if (total === null) return `${matched} minions`;
  return matched === total ? `all ${total} minions` : `about ${matched} of ${total} minions`;
}
