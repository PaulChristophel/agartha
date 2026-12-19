import { isDict } from 'src/utils/ansi.ts';

import { apiClient } from 'src/api/client.ts';

import { buildPayload, type RunCommand } from '../run/command.ts';

export const command = (change: Partial<RunCommand>): RunCommand => ({
  client: 'local',
  async: false,
  batch: '',
  timeout: '',
  tgt: '',
  tgtType: 'glob',
  fun: '',
  args: [],
  kwargs: {},
  ...change,
});

/** Sends a command to salt-api and returns what each minion answered, or the job if it's async. */
export async function send(value: RunCommand): Promise<Record<string, unknown>> {
  const { data } = await apiClient.post<{ return: unknown[] }>('/api/v1/netapi/', [
    buildPayload(value),
  ]);
  const [returned] = data.return;
  return isDict(returned) ? returned : {};
}
