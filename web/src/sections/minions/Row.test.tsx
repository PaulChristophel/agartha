import { it, vi, expect } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import { render, screen } from '@testing-library/react';

import Row from './Row.tsx';

it('leaves the cell blank when a minion does not have the value', () => {
  render(
    <MemoryRouter>
      <table>
        <tbody>
          <Row
            row={{
              id: '1',
              minion_id: 'web1',
              grains: { num_cpus: 4, virtual: null, zero: 0, dns: { search: ['example.com'] } },
              alter_time: '2026-12-19T17:20:41Z',
            }}
            selected={false}
            onSelect={vi.fn()}
            onDeselect={vi.fn()}
          />
        </tbody>
      </table>
    </MemoryRouter>
  );

  const cells = screen.getAllByRole('cell').map((cell) => cell.textContent);
  expect(cells.slice(3, 7)).toEqual(['4', '', '0', '{"search":["example.com"]}']);
});
