import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

export interface InventoryInput extends Sharing {
  name: string;
  description: string;
  tgt: string;
  tgtType: string;
}

/** A named target. */
export interface Inventory extends InventoryInput {
  id: number;
  owner: string;
  editable: boolean;
  /** Whether the user may delete and share it. */
  manageable: boolean;
  /** Who changed the target, if that wasn’t the owner. */
  edited_by: string;
  /** How many saved jobs of all users run on it. */
  used_by: number;
}

const URL = '/api/v1/inventories';

export const useInventories = (enabled = true) =>
  useQuery({
    enabled,
    queryKey: queryKeys.inventories.all(),
    queryFn: async ({ signal }) => (await apiClient.get<Inventory[]>(URL, { signal })).data,
  });

/** Creates an inventory, or replaces the one with the given ID. */
export function useSaveInventory() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id?: number; input: InventoryInput }) =>
      id === undefined ? apiClient.post(URL, input) : apiClient.put(`${URL}/${id}`, input),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.inventories.all() }),
  });
}

export function useDeleteInventory() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.inventories.all() }),
  });
}

/** The target type of whatever runs on an inventory. The target is then its ID. */
export const INVENTORY = 'inventory';

interface Target {
  tgt: string;
  tgtType: string;
}

/** Finds an inventory by its ID or, as people type it, its name. */
export const findInventory = (inventories: Inventory[], tgt: string) =>
  inventories.find(({ id }) => String(id) === tgt) ??
  inventories.find(({ name }) => name.toLowerCase() === tgt.trim().toLowerCase());

/** Shows the name of an inventory instead of its ID. */
export function withInventoryName<T extends Target>(target: T, inventories: Inventory[]): T {
  if (target.tgtType !== INVENTORY) return target;
  return { ...target, tgt: findInventory(inventories, target.tgt)?.name ?? target.tgt };
}

/** Replaces an inventory with its target, because Salt doesn’t know inventories. */
export async function resolveInventory<T extends Target>(target: T): Promise<T> {
  if (target.tgtType !== INVENTORY) return target;
  const { data } = await apiClient.get<Inventory[]>(URL);
  const found = findInventory(data, target.tgt);
  if (!found) throw new Error('The inventory was deleted or isn’t shared any more.');
  return { ...target, tgt: found.tgt, tgtType: found.tgtType };
}
