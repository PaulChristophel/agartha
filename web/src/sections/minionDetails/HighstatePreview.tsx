import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { Preview } from './highstateOutcome.ts';
import StateList from '../conformityDetails/StateList.tsx';
import { FILTERS, type Filter } from '../conformityDetails/states.ts';

interface HighstatePreviewProps {
  minion: string;
  preview: Preview;
  onClose: () => void;
  /** Asks to run the highstate for real. */
  onRun: () => void;
}

/** What a highstate would change, according to a run with test=True. */
const HighstatePreview: React.FC<HighstatePreviewProps> = ({ minion, preview, onClose, onRun }) => {
  const { states, severity, text } = preview;
  const [filter, setFilter] = useState<Filter | undefined>(() =>
    states.some(({ state }) => FILTERS.pending.matches(state)) ? 'pending' : undefined
  );

  return (
    <Dialog open fullWidth maxWidth="lg" onClose={onClose}>
      <DialogTitle sx={{ overflowWrap: 'anywhere' }}>Highstate preview for {minion}</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Alert severity={severity}>{text}</Alert>
          <StateList states={states} filter={filter} onFilter={setFilter} />
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
        <Button variant="contained" onClick={onRun}>
          Run highstate…
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default HighstatePreview;
