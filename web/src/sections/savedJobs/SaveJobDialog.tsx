import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useSaveJob, type SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import type { RunCommand } from '../run/command.ts';
import { parseCommandLine, formatCommandLine } from '../run/cli.ts';

interface SaveJobDialogProps {
  /** The command to save as a new job. */
  command?: RunCommand;
  /** An existing job to change instead. */
  job?: SavedJob;
  onClose: () => void;
}

const SaveJobDialog: React.FC<SaveJobDialogProps> = ({ command, job, onClose }) => {
  const original = job?.command ?? command;
  const originalLine = original ? formatCommandLine(original) : '';
  const [name, setName] = useState(job?.name ?? '');
  const [description, setDescription] = useState(job?.description ?? '');
  const [line, setLine] = useState(originalLine);
  const [shared, setShared] = useState(job?.shared ?? false);
  const [lineError, setLineError] = useState('');
  const saveJob = useSaveJob();

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    let parsed: RunCommand;
    try {
      // Writing the command out and reading it back could change the type of an argument.
      parsed = original && line === originalLine ? original : parseCommandLine(line.trim());
    } catch (error) {
      setLineError(errorMessage(error));
      return;
    }
    saveJob.mutate(
      { id: job?.id, input: { name, description, command: parsed, shared } },
      { onSuccess: onClose }
    );
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{job ? 'Edit saved job' : 'Save job'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              autoFocus
              required
              label="Name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 255 } }}
            />
            <TextField
              multiline
              label="Description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
            />
            <TextField
              required
              multiline
              label="Command"
              placeholder="salt '*' state.apply"
              value={line}
              error={lineError !== ''}
              helperText={lineError || 'Written as on the command line.'}
              onChange={(event) => {
                setLineError('');
                setLine(event.target.value);
              }}
              slotProps={{ htmlInput: { style: { fontFamily: 'monospace' } } }}
            />
            <FormControlLabel
              control={
                <Checkbox checked={shared} onChange={(event) => setShared(event.target.checked)} />
              }
              label="Share with everyone"
            />
            {shared && (
              <Alert severity="info">
                Everyone with Salt access will see the whole command, so leave out passwords. Only
                you and superusers can change it.
              </Alert>
            )}
            {saveJob.error && <Alert severity="error">{errorMessage(saveJob.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={!name.trim() || !line.trim() || saveJob.isPending}
          >
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default SaveJobDialog;
