import { it, vi, expect, describe, beforeEach } from 'vitest';

import { type Inventory, resolveInventory, withInventoryName } from './useInventories.ts';

const mocks = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('src/api/client.ts', () => ({ apiClient: mocks }));

const web = { id: 3, name: 'Web servers', tgt: 'web*', tgtType: 'glob' } as Inventory;

describe('inventories', () => {
  beforeEach(() => mocks.get.mockReset().mockResolvedValue({ data: [web] }));

  it('leaves Salt targets alone', async () => {
    const target = { tgt: '3', tgtType: 'glob' };
    expect(await resolveInventory(target)).toBe(target);
    expect(mocks.get).not.toHaveBeenCalled();
  });

  it.each(['3', 'web servers'])('finds %s', async (tgt) => {
    const resolved = await resolveInventory({ tgt, tgtType: 'inventory', fun: 'test.ping' });
    expect(resolved).toEqual({ tgt: 'web*', tgtType: 'glob', fun: 'test.ping' });
  });

  it('never sends a missing inventory to Salt', async () => {
    await expect(resolveInventory({ tgt: '4', tgtType: 'inventory' })).rejects.toThrow('deleted');
  });

  it('shows names', () => {
    expect(withInventoryName({ tgt: '3', tgtType: 'inventory' }, [web]).tgt).toBe('Web servers');
    expect(withInventoryName({ tgt: '4', tgtType: 'inventory' }, [web]).tgt).toBe('4');
  });
});
