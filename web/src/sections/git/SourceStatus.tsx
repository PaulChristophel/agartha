import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

/** What playbooks and device lists show of what they follow. */
export interface FollowedSource {
  url: string;
  ref: string;
  /** Set if it is an inventory plugin and no repository. */
  plugin?: string;
  automatic: boolean;
  commit: string;
  error: string;
  checked_at: string;
  user: string;
}

interface SourceStatusProps {
  source: FollowedSource;
  /** The part of the repository, such as "folder plays". */
  part: string;
  /** What new commits do on their own. */
  effect: string;
  /** What stays after stopping. */
  kept: string;
  editable: boolean;
  disabled: boolean;
  pending: boolean;
  /** Why the last action failed. */
  failure: unknown;
  onSync: () => void;
  onStop: () => void;
  /** Asks for another repository. */
  onChange: () => void;
}

/** Shows the Git repository or the plugin that something follows. */
const SourceStatus: React.FC<SourceStatusProps> = ({
  source,
  part,
  effect,
  kept,
  editable,
  disabled,
  pending,
  failure,
  onSync,
  onStop,
  onChange,
}) => {
  const [stopping, setStopping] = useState(false);
  const problem = failure ? errorMessage(failure) : source.error;
  return (
    <Stack component={Paper} variant="outlined" spacing={1} sx={{ p: 2, mb: 1 }}>
      <Typography sx={{ overflowWrap: 'anywhere' }}>
        Follows <strong>{source.plugin || source.url}</strong>
        {source.ref && `, ${source.ref}`}
        {part && `, ${part}`}
      </Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {source.plugin ? (
          'Checked '
        ) : (
          <>
            Commit <code>{source.commit.slice(0, 12)}</code>, checked{' '}
          </>
        )}
        {formatTime(source.checked_at)}.{' '}
        {source.automatic ? effect : 'Changes only arrive when someone presses Sync now.'} Set up by{' '}
        {source.user}. To change the contents, change them{' '}
        {source.plugin ? 'where the plugin finds them' : 'in Git'}.
      </Typography>
      {problem && <Alert severity="error">The last sync failed: {problem}</Alert>}
      {editable && (
        <Stack direction="row" spacing={1}>
          <Button size="small" variant="outlined" disabled={disabled || pending} onClick={onSync}>
            {pending ? 'Syncing…' : 'Sync now'}
          </Button>
          <Button size="small" disabled={disabled || pending} onClick={onChange}>
            Change…
          </Button>
          <Button
            size="small"
            color="error"
            disabled={disabled || pending}
            onClick={() => setStopping(true)}
          >
            Stop following
          </Button>
        </Stack>
      )}
      {stopping && (
        <ConfirmDialog
          title={source.plugin ? 'Stop following the plugin?' : 'Stop following the repository?'}
          action="Stop following"
          disabled={pending}
          onClose={() => setStopping(false)}
          onConfirm={onStop}
        >
          <Typography>{kept}</Typography>
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default SourceStatus;
