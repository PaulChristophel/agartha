import { isDict } from 'src/utils/ansi.ts';

import type { SaltAccess } from 'src/api/saltAccess.ts';
import { apiClient, isApiError } from 'src/api/client.ts';

import { buildPayload, type RunCommand } from '../run/command.ts';

const POLL_INTERVAL = 1_000;

// Agartha returns at most this many results with their contents at once.
const PAGE_SIZE = 10;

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

/** Starts a command on the minions. Returns no job ID if none matched the target. */
export async function start(
  value: RunCommand
): Promise<{ jid: string | undefined; minions: string[] }> {
  const { data } = await apiClient.post<{ return: unknown[] }>('/api/v1/netapi/', [
    buildPayload({ ...value, async: true }),
  ]);
  const [returned] = data.return;
  const { jid, minions } = isDict(returned) ? returned : {};
  return {
    jid: typeof jid === 'string' ? jid : undefined,
    minions: Array.isArray(minions) ? minions.map(String) : [],
  };
}

/** Runs a command and waits for its result, so it must be quick. */
export async function call(value: RunCommand): Promise<unknown> {
  const { data } = await apiClient.post<{ return: unknown[] }>('/api/v1/netapi/', [
    buildPayload(value),
  ]);
  return data.return[0];
}

interface ReturnPage {
  results: { id: string; return?: unknown }[];
  paging: { count: number };
}

async function fetchReturns(params: Record<string, unknown>): Promise<ReturnPage> {
  try {
    const { data } = await apiClient.get<ReturnPage>('/api/v1/salt_return', { params });
    return data;
  } catch (error) {
    // Nothing is recorded yet.
    if (isApiError(error) && error.status === 404) return { results: [], paging: { count: 0 } };
    throw error;
  }
}

/** Tells apart minions that are down from results that the user can't see. */
async function requireReadAccess() {
  const { data } = await apiClient.get<SaltAccess>('/api/v1/salt_access');
  if (!data.all_minions && !data.all_jobs && data.targets.length === 0) {
    throw new Error('Your Salt permissions don’t let Agartha show you the results of commands.');
  }
}

/**
 * Runs a command and returns what each minion answered, or false for those that didn't.
 *
 * Salt keeps a request open until it gives up on minions that are down. That takes longer than
 * many gateways allow, so this starts a job and reads its results from Agartha's records. It stops
 * waiting when no further minion has answered for `patience` milliseconds.
 */
export async function ask(value: RunCommand, patience: number): Promise<Record<string, unknown>> {
  const { jid, minions } = await start(value);
  if (!jid) return {};

  let answered = 0;
  let deadline = Date.now() + patience;
  while (answered < minions.length && Date.now() < deadline) {
    await new Promise((resolve) => {
      setTimeout(resolve, POLL_INTERVAL);
    });
    try {
      const { count } = (await fetchReturns({ jid, per_page: 1 })).paging;
      if (count > answered) {
        answered = count;
        deadline = Date.now() + patience;
      }
    } catch (error) {
      // The server can be briefly unavailable.
      const status = isApiError(error) ? error.status : null;
      if (status !== null && status < 500) throw error;
    }
  }

  if (answered === 0 && minions.length > 0) await requireReadAccess();

  const answers: Record<string, unknown> = Object.fromEntries(minions.map((id) => [id, false]));
  for (let page = 1; (page - 1) * PAGE_SIZE < answered; page += 1) {
    const { results } = await fetchReturns({
      jid,
      page,
      per_page: PAGE_SIZE,
      order_by: 'id',
      load_return: true,
    });
    results.forEach((result) => {
      answers[result.id] = result.return;
    });
  }
  return answers;
}
