import { it, vi, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Route, Routes, MemoryRouter } from 'react-router-dom';

import { ReturnDetailsView } from 'src/sections/returnDetails';
import { ConformityDetailsView } from 'src/sections/conformityDetails';

const JID = '20261219172022742426';

const result = vi.hoisted(() => ({
  alterTime: '2026-12-19T17:20:41Z',
  fullRet: {},
  fun: 'state.apply',
  returnId: 'web1',
  returnJid: '20261219172022742426',
  returnData: {},
  success: true,
  isLoading: false,
  error: null,
}));

vi.mock('src/hooks/saltReturn/useSaltReturn.ts', () => ({ default: () => result }));
vi.mock('src/hooks/highState/useHighState.ts', () => ({ default: () => result }));
vi.mock('src/hooks/conformity/useConformity.ts', () => ({
  default: () => ({ trueCount: 0, falseCount: 0, changedCount: 0, unchangedCount: 0 }),
}));

it.each([
  ['return', '/return/:jid/:id', `/return/${JID}/web1`, ReturnDetailsView],
  ['conformity', '/conformity/:id', '/conformity/web1', ConformityDetailsView],
])('links the job ID on the %s details page to the job', (_, path, url, View) => {
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path={path} element={<View />} />
      </Routes>
    </MemoryRouter>
  );

  expect(screen.getByRole('link', { name: JID })).toHaveAttribute('href', `/job/${JID}`);
});
