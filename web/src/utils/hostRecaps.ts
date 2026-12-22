import type { HostRecap } from 'src/hooks/runs/useRuns.ts';

/** Whether the playbook failed on the host or couldn't reach it. */
export const recapFailed = ({ failures, unreachable }: HostRecap) => failures + unreachable > 0;

/** One line such as "3 hosts: 2 ok, 1 failed". */
export const recapSummary = (hosts: HostRecap[]) => {
  const failed = hosts.filter(recapFailed).length;
  const changed = hosts.filter((recap) => !recapFailed(recap) && recap.changed > 0).length;
  const ok = hosts.length - failed - changed;
  const parts = [
    ok > 0 && `${ok} ok`,
    changed > 0 && `${changed} changed`,
    failed > 0 && `${failed} failed`,
  ].filter(Boolean);
  return `${hosts.length} ${hosts.length === 1 ? 'host' : 'hosts'}: ${parts.join(', ')}`;
};
