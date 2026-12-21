import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';

import {
  usePlaybookSource,
  type PlaybookDetail,
  type PlaybookSource,
} from 'src/hooks/playbooks/usePlaybooks.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

interface SourceStatusProps {
  id: number;
  source: PlaybookSource;
  editable: boolean;
  disabled: boolean;
  /** Asks for another repository. */
  onChange: () => void;
  onDone: (playbook: PlaybookDetail) => void;
}

/** Shows the Git repository that a playbook follows. */
const SourceStatus: React.FC<SourceStatusProps> = ({
  id,
  source,
  editable,
  disabled,
  onChange,
  onDone,
}) => {
  const change = usePlaybookSource();
  const [stopping, setStopping] = useState(false);
  const problem = change.error ? errorMessage(change.error) : source.error;
  const run = (next: 'sync' | null) =>
    change.mutate(
      { id, source: next },
      {
        onSuccess: (playbook) => {
          setStopping(false);
          onDone(playbook);
        },
      }
    );
  return (
    <Stack component={Paper} variant="outlined" spacing={1} sx={{ p: 2, mb: 1 }}>
      <Typography sx={{ overflowWrap: 'anywhere' }}>
        Follows <strong>{source.url}</strong>
        {source.ref && `, ${source.ref}`}
        {source.folder && `, folder ${source.folder}`}
      </Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Commit <code>{source.commit.slice(0, 12)}</code>, checked {formatTime(source.checked_at)}.{' '}
        {source.automatic
          ? 'New commits become new versions on their own.'
          : 'New commits only arrive when someone presses Sync now.'}{' '}
        Set up by {source.user}. To change the contents, change them in Git.
      </Typography>
      {problem && <Alert severity="error">The last sync failed: {problem}</Alert>}
      {editable && (
        <Stack direction="row" spacing={1}>
          <Button
            size="small"
            variant="outlined"
            disabled={disabled || change.isPending}
            onClick={() => run('sync')}
          >
            {change.isPending ? 'Syncing…' : 'Sync now'}
          </Button>
          <Button size="small" disabled={disabled || change.isPending} onClick={onChange}>
            Change…
          </Button>
          <Button
            size="small"
            color="error"
            disabled={disabled || change.isPending}
            onClick={() => setStopping(true)}
          >
            Stop following
          </Button>
        </Stack>
      )}
      {stopping && (
        <ConfirmDialog
          title="Stop following the repository?"
          action="Stop following"
          disabled={change.isPending}
          onClose={() => setStopping(false)}
          onConfirm={() => run(null)}
        >
          <Typography>
            The playbook keeps its contents and versions, and can be edited here again.
          </Typography>
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default SourceStatus;
