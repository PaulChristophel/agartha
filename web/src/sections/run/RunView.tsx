import React, { lazy, useState, Suspense } from 'react';

import Box from '@mui/material/Box';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Typography from '@mui/material/Typography';

import { runPath } from './form.ts';
import OutputView from './OutputView.tsx';
import { useRunner } from './useRunner.ts';
import type { RunCommand } from './command.ts';
import RecentCommands from './RecentCommands.tsx';
import FreezeNotice from '../freezes/FreezeNotice.tsx';
import SaveJobDialog from '../savedJobs/SaveJobDialog.tsx';
import { parseCommandLine, formatCommandLine } from './cli.ts';
import { rememberCommand, type RecentCommand } from './recentCommands.ts';

const CLIView = lazy(() => import('./CLIView.tsx'));
const FormattedView = lazy(() => import('./FormattedView.tsx'));

const loading = <Typography sx={{ color: 'text.secondary' }}>Loading run tools…</Typography>;

const RunView: React.FC = () => {
  const [cliLine, setCliLine] = useState(
    () => new URLSearchParams(window.location.search).get('cli') ?? ''
  );
  const [tab, setTab] = useState(cliLine ? 1 : 0);
  const [saving, setSaving] = useState<RunCommand | null>(null);
  const [formVersion, setFormVersion] = useState(0);
  const { results, run, clear } = useRunner();

  const pick = ({ line, path }: RecentCommand) => {
    window.history.replaceState(window.history.state, '', path ?? runPath(parseCommandLine(line)));
    // The form can't show every command, but the command line can.
    const inCli = new URLSearchParams(window.location.search).get('cli');
    setCliLine(inCli ?? '');
    if (inCli) setTab(1);
    // The form reads the address when it is created.
    else setFormVersion((version) => version + 1);
  };

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <FreezeNotice />
      <Box sx={{ p: 3, borderRadius: 1, border: 1, borderColor: 'text.secondary' }}>
        <Typography variant="h4" gutterBottom>
          Run
        </Typography>
        <Tabs value={tab} onChange={(_event, value: number) => setTab(value)} sx={{ mb: 3 }}>
          <Tab label="Formatted" />
          <Tab label="CLI" />
        </Tabs>
        {/* Stays mounted so that switching tabs keeps what was entered. */}
        <Box hidden={tab !== 0}>
          <Suspense fallback={loading}>
            <Box sx={{ display: 'flex', justifyContent: 'flex-end', mb: 1 }}>
              <RecentCommands onPick={pick} />
            </Box>
            <FormattedView
              key={formVersion}
              onRun={(command, path) => {
                rememberCommand(formatCommandLine(command), path);
                void run(command);
              }}
              onSave={setSaving}
            />
          </Suspense>
        </Box>
        {tab === 1 && (
          <Suspense fallback={loading}>
            <CLIView initialLine={cliLine} />
          </Suspense>
        )}
      </Box>
      {tab === 0 && (
        <OutputView results={results} onClear={clear} onRun={(command) => void run(command)} />
      )}
      {saving && <SaveJobDialog command={saving} onClose={() => setSaving(null)} />}
    </Box>
  );
};

export default RunView;
