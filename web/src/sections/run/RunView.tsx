import React, { lazy, useState, Suspense } from 'react';

import Box from '@mui/material/Box';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Typography from '@mui/material/Typography';

import OutputView from './OutputView.tsx';
import { useRunner } from './useRunner.ts';
import type { RunCommand } from './command.ts';
import SaveJobDialog from '../savedJobs/SaveJobDialog.tsx';

const CLIView = lazy(() => import('./CLIView.tsx'));
const FormattedView = lazy(() => import('./FormattedView.tsx'));

const loading = <Typography sx={{ color: 'text.secondary' }}>Loading run tools…</Typography>;

const RunView: React.FC = () => {
  const [initialLine] = useState(
    () => new URLSearchParams(window.location.search).get('cli') ?? ''
  );
  const [tab, setTab] = useState(initialLine ? 1 : 0);
  const [saving, setSaving] = useState<RunCommand | null>(null);
  const { results, run, clear } = useRunner();

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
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
            <FormattedView onRun={(command) => void run(command)} onSave={setSaving} />
          </Suspense>
        </Box>
        {tab === 1 && (
          <Suspense fallback={loading}>
            <CLIView initialLine={initialLine} />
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
