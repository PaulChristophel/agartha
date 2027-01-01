import { it, vi, expect, describe, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import { Link, Route, Routes, useLocation, MemoryRouter } from 'react-router-dom';

import ErrorBoundary from './ErrorBoundary.tsx';

const Broken = ({ error }: { error: unknown }) => {
  throw error;
};

const Pages = ({ error }: { error: unknown }) => (
  <>
    <Link to="/fine">Another page</Link>
    <ErrorBoundary resetKey={useLocation().pathname}>
      <Routes>
        <Route path="/" element={<Broken error={error} />} />
        <Route path="/fine" element="All is well" />
      </Routes>
    </ErrorBoundary>
  </>
);

const show = (error: unknown) =>
  render(
    <MemoryRouter>
      <Pages error={error} />
    </MemoryRouter>
  );

describe('ErrorBoundary', () => {
  // React logs the errors that it catches.
  beforeEach(() => void vi.spyOn(console, 'error').mockImplementation(() => {}));

  it('shows the error, and the next page again', () => {
    show(new TypeError('kwargs is null'));
    expect(screen.getByRole('alert')).toHaveTextContent('Something went wrong on this page');
    expect(screen.getByRole('alert')).toHaveTextContent('kwargs is null');
    fireEvent.click(screen.getByRole('link', { name: 'Another page' }));
    expect(screen.getByText('All is well')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it.each([
    'Failed to fetch dynamically imported module: https://agartha/assets/jobs-1.js',
    'error loading dynamically imported module: https://agartha/assets/jobs-1.js',
    'Importing a module script failed.',
    'Unable to preload CSS for /assets/jobs-1.css',
  ])('suggests an update for “%s”', (message) => {
    show(new TypeError(message));
    expect(screen.getByRole('alert')).toHaveTextContent('Agartha may have been updated');
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
  });

  it('shows what isn’t an error, too', () => {
    show('just text');
    expect(screen.getByRole('alert')).toHaveTextContent('just text');
  });
});
