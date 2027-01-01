import '@testing-library/jest-dom/vitest';
import { MemoryRouter } from 'react-router-dom';
import { it, expect, describe, afterEach } from 'vitest';
import { render, screen, cleanup } from '@testing-library/react';

import { readForm } from './form.ts';
import { parseCommandLine } from './cli.ts';
import RunStateButton from './RunStateButton.tsx';

const show = (stateID: unknown, sls: unknown, minions = ['web1', 'web2']) =>
  render(
    <MemoryRouter>
      <RunStateButton minions={minions} stateID={stateID} sls={sls} />
    </MemoryRouter>
  );
const href = () => screen.getByRole('link', { name: 'Run this state' }).getAttribute('href') ?? '';

describe('RunStateButton', () => {
  afterEach(() => {
    cleanup();
    window.history.replaceState(null, '', '/');
  });

  it('fills in the form, with a test', () => {
    show('install nginx', 'webserver.nginx');
    window.history.replaceState(null, '', href());
    expect(readForm()).toMatchObject({
      client: 'local',
      tgt: 'web1,web2',
      tgtType: 'list',
      fun: 'state.sls_id',
      args: 'install nginx,webserver.nginx',
      test: true,
    });
  });

  it.each(['/etc/nginx/a,b.conf', '123', "it's done", 'a=b', '[x]', 'true'])(
    'keeps the ID %s as it is',
    (id) => {
      show(id, 'web');
      const params = new URL(href(), 'http://x').searchParams;
      const cli = params.get('cli');
      if (cli) {
        expect(parseCommandLine(cli)).toMatchObject({
          fun: 'state.sls_id',
          args: [id, 'web'],
          kwargs: { test: true },
        });
      } else {
        expect(params.get('args')).toBe(`${id},web`);
        expect(params.has('test')).toBe(false);
      }
    }
  );

  it.each([
    [undefined, 'web', ['web1']],
    ['nginx', '', ['web1']],
    ['nginx', 'web', []],
  ])('is missing when Salt could not find the state or minion', (id, sls, minions) => {
    show(id, sls, minions);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });
});
