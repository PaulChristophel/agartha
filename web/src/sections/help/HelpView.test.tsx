import userEvent from '@testing-library/user-event';
import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import { Route, Routes, matchPath, MemoryRouter } from 'react-router-dom';

import HelpView from './HelpView.tsx';
import { guides, anchorOf } from './guides.ts';
import routes from '../../routes/sections.tsx?raw';

const scroll = vi.fn();

const show = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/help/:guide?" element={<HelpView />} />
      </Routes>
    </MemoryRouter>
  );

describe('HelpView', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = scroll;
    window.scrollTo = vi.fn() as typeof window.scrollTo;
  });

  it('starts with the first guide and opens the others', async () => {
    show('/help');
    expect(screen.getByRole('heading', { name: 'Getting started' })).toBeVisible();
    const list = screen.getByRole('navigation', { name: 'Guides' });
    await userEvent.click(within(list).getByText('Coming from Tower'));
    expect(screen.getByRole('heading', { name: 'Coming from Tower' })).toBeVisible();
    expect(screen.getByRole('cell', { name: 'Job template' })).toBeVisible();
    expect(screen.queryByRole('heading', { name: 'Getting started' })).toBeNull();
  });

  it('goes to the section in the address', () => {
    show('/help/permissions#why-dont-i-see-a-minion');
    expect(scroll.mock.contexts[0]).toBe(
      screen.getByRole('heading', { name: 'Why don’t I see a minion?'.replace('’', "'") })
    );
  });

  it('says that a guide is missing', () => {
    show('/help/nothing');
    expect(screen.getByText(/There is no such guide/)).toBeVisible();
  });
});

describe('links to and in the guides', () => {
  const paths = [...routes.matchAll(/path: '([^'*]+)'/g)].map(([, path]) => `/${path}`);
  const sources = import.meta.glob<string>('../../**/*.tsx', {
    query: '?raw',
    import: 'default',
    eager: true,
  });
  const links = [
    ...guides.flatMap(({ id, text }) =>
      [...text.matchAll(/\]\(([^)]+)\)/g)].map(([, link]) =>
        link.startsWith('#') ? `/help/${id}${link}` : link
      )
    ),
    ...Object.values(sources).flatMap((source) =>
      [...source.matchAll(/<HelpLink to="([^"]+)"/g)].map(([, link]) => `/help/${link}`)
    ),
  ];

  it('finds some', () => expect(links.length).toBeGreaterThan(20));

  it.each([...new Set(links)])('%s leads somewhere', (link) => {
    const [path, anchor] = link.split('#');
    expect(paths.some((route) => matchPath(route, path))).toBe(true);
    if (!path.startsWith('/help/')) return;
    const guide = guides.find(({ id }) => path === `/help/${id}`);
    expect(guide).toBeDefined();
    if (anchor) {
      const headings = [...(guide?.text ?? '').matchAll(/^## (.+)$/gm)].map(([, text]) => text);
      expect(headings.map(anchorOf)).toContain(anchor);
    }
  });
});
