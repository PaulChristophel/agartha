import { useRef, useState, useCallback } from 'react';

import { resolveInventory } from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { apiClient } from 'src/api/client.ts';

import type { ClientType } from './command.ts';

export interface FunctionDocs {
  /** The minion, or the master, that the documentation comes from. */
  source: string;
  docs: Record<string, string | null>;
}

/** Finds one minion to ask for documentation, so that a broad target is not queried as a whole. */
async function findDocMinion(tgt: string, tgtType: string): Promise<string> {
  if (tgtType === 'list' && tgt.trim()) return tgt.split(',')[0].trim();
  if (tgtType === 'glob' && tgt.trim() && !/[*?[\]]/.test(tgt)) return tgt.trim();
  const { data } = await apiClient.get<{ results: { minion_id: string }[] }>(
    '/api/v1/salt_minion',
    { params: { page: 1, per_page: 1, load_grains: false, load_pillar: false } }
  );
  if (!data.results[0]) throw new Error('No minion is available to provide documentation.');
  return data.results[0].minion_id;
}

async function fetchDocs(client: ClientType, tgt: string, tgtType: string): Promise<FunctionDocs> {
  const onMaster = client === 'runner' || client === 'wheel';
  const target = await resolveInventory({ tgt, tgtType: onMaster ? '' : tgtType });
  const source = onMaster ? 'master' : await findDocMinion(target.tgt, target.tgtType);
  const { data } = await apiClient.post<{ return: Record<string, unknown>[] }>('/api/v1/netapi/', [
    onMaster
      ? { client: 'runner', fun: `doc.${client}` }
      : { client: 'local', fun: 'sys.doc', tgt: source, tgt_type: 'list' },
  ]);
  const docs = onMaster ? data.return[0] : data.return[0]?.[source];
  if (!docs || typeof docs !== 'object') {
    throw new Error(`${source} did not return any documentation.`);
  }
  return { source, docs: docs as FunctionDocs['docs'] };
}

/** Loads function names and documentation on request, once per client type. */
export default function useFunctionDocs(client: ClientType) {
  const key = client === 'ssh' ? 'local' : client;
  const [loaded, setLoaded] = useState<Partial<Record<ClientType, FunctionDocs>>>({});
  const [errors, setErrors] = useState<Partial<Record<ClientType, string>>>({});
  const pending = useRef(new Set<ClientType>());

  const load = useCallback(
    async (tgt: string, tgtType: string) => {
      if (loaded[key] || pending.current.has(key)) return;
      pending.current.add(key);
      setErrors((current) => ({ ...current, [key]: undefined }));
      try {
        const docs = await fetchDocs(key, tgt, tgtType);
        setLoaded((current) => ({ ...current, [key]: docs }));
      } catch (error) {
        setErrors((current) => ({
          ...current,
          [key]: errorMessage(error),
        }));
      } finally {
        pending.current.delete(key);
      }
    },
    [key, loaded]
  );

  return { functionDocs: loaded[key], error: errors[key], load };
}
