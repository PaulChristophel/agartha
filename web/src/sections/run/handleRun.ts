import { apiClient, isApiError } from 'src/api/client.ts';

import { formatReturn } from './formatReturn.ts';
import { buildPayload, type RunCommand } from './command.ts';

export interface RunOutput {
  output: string;
  jid?: string;
}

export async function handleRun(command: RunCommand): Promise<RunOutput> {
  let returned: unknown[];
  try {
    const response = await apiClient.post<{ return: unknown[] }>('/api/v1/netapi/', [
      buildPayload(command),
    ]);
    returned = response.data.return;
  } catch (error) {
    if (isApiError(error) && error.details) {
      const details =
        typeof error.details === 'string' ? error.details : JSON.stringify(error.details);
      throw new Error(`${error.message}: ${details}`, { cause: error });
    }
    throw error;
  }

  const jid = (returned[0] as { jid?: unknown } | null | undefined)?.jid;
  return {
    output: formatReturn(command, returned),
    jid: command.async && typeof jid === 'string' ? jid : undefined,
  };
}
