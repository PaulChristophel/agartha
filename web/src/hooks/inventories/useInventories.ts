import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import type { Sharing } from '../teams/useTeams.ts';

/** Something that Ansible manages without a Salt minion. */
export interface Device {
  name: string;
  /** Empty if the name is the address. */
  address?: string;
  port?: number;
  user?: string;
  groups?: string[];
  variables?: Record<string, unknown>;
  /** The SSH keys that the device may identify itself with. */
  host_keys?: string[];
}

export interface DeviceGroup {
  name: string;
  variables?: Record<string, unknown>;
  children?: string[];
}

export interface DeviceList {
  devices: Device[];
  groups?: DeviceGroup[];
  /** For all devices. */
  variables?: Record<string, unknown>;
}

/** A group of minions with its variables. */
export interface MinionGroup {
  name: string;
  /** Minion IDs with wildcards. Without any, all minions belong to it. */
  minions?: string[];
  variables?: Record<string, unknown>;
}

/** What Ansible gets to know about minions. */
export interface InventoryAnsible {
  variables?: Record<string, unknown>;
  groups?: MinionGroup[];
}

export interface InventoryInput extends Sharing {
  name: string;
  description: string;
  tgt: string;
  tgtType: string;
  /** For the target type devices. The target is then the minion that reaches them. */
  devices?: DeviceList;
  /** For Salt targets. */
  ansible?: InventoryAnsible;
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
  /** How many devices it lists. The list of inventories leaves out the devices. */
  device_count?: number;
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

/** An inventory with its devices. */
export const useInventory = (id: string, enabled = true) =>
  useQuery({
    enabled,
    queryKey: queryKeys.inventories.detail(id),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Inventory>(`${URL}/${encodeURIComponent(id)}`, { signal })).data,
    // The form shows what the user changes, which must not be replaced meanwhile.
    refetchOnWindowFocus: false,
  });

/** Reads an Ansible inventory file, without storing it. */
export const parseInventory = async (content: string) =>
  (await apiClient.post<DeviceList & { warnings: string[] }>(`${URL}/parse`, { content })).data;

/** Creates an inventory, or replaces the one with the given ID. */
export function useSaveInventory() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id?: number; input: InventoryInput }) =>
      id === undefined
        ? apiClient.post<Inventory>(URL, input)
        : apiClient.put<Inventory>(`${URL}/${id}`, input),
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

/** The target type of inventories that list devices without a minion. */
export const DEVICES = 'devices';

export const listsDevices = ({ tgtType }: Target) => tgtType === DEVICES;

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
  if (listsDevices(found)) {
    throw new Error(
      `${found.name} lists devices without a minion. Only playbooks from a runner can use it.`
    );
  }
  return { ...target, tgt: found.tgt, tgtType: found.tgtType };
}
