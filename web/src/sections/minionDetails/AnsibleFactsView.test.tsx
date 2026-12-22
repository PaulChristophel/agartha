import { it, expect, describe } from 'vitest';
import { render, screen } from '@testing-library/react';

import AnsibleFactsView from './AnsibleFactsView.tsx';

describe('AnsibleFactsView', () => {
  it('shows the main facts and the run that gathered them', () => {
    render(
      <AnsibleFactsView
        facts={{
          minion: 'web1',
          run_id: 7,
          run_name: 'Patch web servers',
          facts: { ansible_kernel: '6.12.0', ansible_architecture: 'x86_64' },
          facts_at: '2026-12-22T12:00:00Z',
        }}
      />
    );
    expect(screen.getByText(/Facts from Patch web servers/)).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Facts' })).toHaveTextContent('6.12.0');
    expect(screen.getByText('All facts')).toBeInTheDocument();
  });
});
