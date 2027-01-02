import { resolveInventory } from 'src/hooks/inventories/useInventories.ts';

import { apiClient, isApiError } from 'src/api/client.ts';

import { buildPayload, type RunCommand } from './command.ts';
import { formatReturn, failedMinions } from './formatReturn.ts';

// Salt only answers when all minions did or when it gives up on those that are down. A proxy in front
// of Agartha may not wait that long, but the command still runs.
const GATEWAY_TIMEOUT =
  'A proxy in front of Agartha stopped waiting for Salt. The command is probably still running: ' +
  'find its results under Jobs. Run it with Async (--async) to get the job right away.';

export interface RunOutput {
  output: string;
  jid?: string;
  /** The minions where the command failed, if its results came back. */
  failed: string[];
}

export async function handleRun(given: RunCommand): Promise<RunOutput> {
  const command = await resolveInventory(given);
  let returned: unknown[];
  let sshJob: unknown;
  try {
    const response = await apiClient.post<{ return: unknown[] }>('/api/v1/netapi/', [
      buildPayload(command),
    ]);
    returned = response.data.return;
    // Agartha names the jobs of salt-ssh, because Salt doesn't tell their IDs.
    sshJob = response.headers?.['x-salt-jid'];
  } catch (error) {
    if (isApiError(error) && error.status === 504)
      throw new Error(GATEWAY_TIMEOUT, { cause: error });
    const reason = isApiError(error) && (error.details as { message?: unknown } | null)?.message;
    if (typeof reason === 'string') throw new Error(reason, { cause: error });
    if (isApiError(error) && error.details) {
      const details =
        typeof error.details === 'string' ? error.details : JSON.stringify(error.details);
      throw new Error(`${error.message}: ${details}`, { cause: error });
    }
    throw error;
  }

  const jid =
    command.client === 'ssh'
      ? sshJob
      : command.async && (returned[0] as { jid?: unknown } | null | undefined)?.jid;
  return {
    output: formatReturn(command, returned),
    jid: typeof jid === 'string' && jid ? jid : undefined,
    failed: failedMinions(command, returned),
  };
}
