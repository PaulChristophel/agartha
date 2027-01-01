import React, { useState } from 'react';
import { Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import CircularProgress from '@mui/material/CircularProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  type FailingState,
  useFailingStateMinions,
} from 'src/hooks/conformity/useFailingStates.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import RunStateButton from '../run/RunStateButton.tsx';

interface FailingStateDialogProps {
  state: FailingState;
  onClose: () => void;
}

/** Lists all minions on which a state fails, to do something with them. */
const FailingStateDialog: React.FC<FailingStateDialogProps> = ({ state, onClose }) => {
  const { data: minions = [], error, isPending } = useFailingStateMinions(state);
  // Usually all are meant, so this keeps those that aren't.
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  const chosen = minions.filter((id) => !left.has(id));

  const toggle = (id: string) => {
    const next = new Set(left);
    if (!next.delete(id)) next.add(id);
    setLeft(next);
  };

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle sx={{ overflowWrap: 'anywhere' }}>
        Minions where “{state.state_id}” fails
      </DialogTitle>
      <DialogContent>
        <Typography variant="body2" sx={{ color: 'text.secondary', mb: 1 }}>
          {state.state}
          {state.sls && ` in ${state.sls}`}
        </Typography>
        {isPending && <CircularProgress size={24} />}
        {error && <Alert severity="error">{errorMessage(error)}</Alert>}
        {!isPending && !error && minions.length === 0 && (
          <Typography>It doesn’t fail on any minion now.</Typography>
        )}
        {minions.length > 0 && (
          <>
            <FormControlLabel
              control={
                <Checkbox
                  size="small"
                  checked={chosen.length === minions.length}
                  indeterminate={chosen.length > 0 && chosen.length < minions.length}
                  onChange={() => setLeft(new Set(chosen.length === minions.length ? minions : []))}
                />
              }
              label={`${chosen.length} of ${minions.length} selected`}
            />
            <Box component="ul" sx={{ listStyle: 'none', p: 0, m: 0 }}>
              {minions.map((id) => (
                <li key={id}>
                  <Checkbox
                    size="small"
                    checked={!left.has(id)}
                    onChange={() => toggle(id)}
                    slotProps={{ input: { 'aria-label': `Select ${id}` } }}
                  />
                  <Link
                    component={RouterLink}
                    to={`/conformity/${encodeURIComponent(id)}?filter=failed`}
                  >
                    {id}
                  </Link>
                </li>
              ))}
            </Box>
          </>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
        <RunStateButton minions={chosen} stateID={state.state_id} sls={state.sls} />
        {chosen.length > 0 && (
          <Button
            variant="contained"
            component={RouterLink}
            to={`/run?${new URLSearchParams({ tgt: chosen.join(','), tgt_type: 'list' })}`}
          >
            Run a command on these
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
};

export default FailingStateDialog;
