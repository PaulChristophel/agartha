import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';
import {
  type Repository,
  useSavePlaybook,
  usePlaybookSource,
  type PlaybookInput,
  type PlaybookDetail,
  useLookUpRepository,
} from 'src/hooks/playbooks/usePlaybooks.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

interface SourceDialogProps {
  /** Without a stored playbook, the dialog creates one. */
  playbook?: PlaybookDetail;
  /** The name, description and sharing of a new playbook. */
  draft: PlaybookInput;
  onSaved: (playbook: PlaybookDetail) => void;
  onClose: () => void;
}

/** Makes a playbook follow a Git repository. */
const SourceDialog: React.FC<SourceDialogProps> = ({ playbook, draft, onSaved, onClose }) => {
  const current = playbook?.source;
  const [where, setWhere] = useState({
    url: current?.url ?? '',
    ref: current?.ref ?? '',
    folder: current?.folder ?? '',
    credential_id: current?.credential_id ?? null,
  });
  const [found, setFound] = useState<Repository | null>(null);
  const [name, setName] = useState(draft.name);
  const [entry, setEntry] = useState(current?.entry ?? '');
  const [automatic, setAutomatic] = useState(current?.automatic ?? true);
  // It stays if only following fails, so that a second try doesn't create another one.
  const [created, setCreated] = useState<PlaybookDetail>();
  const { data: enabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, enabled);
  const tokens = credentials.filter(({ kind }) => kind === 'git_token');
  const lookUp = useLookUpRepository();
  const save = useSavePlaybook();
  const follow = usePlaybookSource();
  const pending = lookUp.isPending || save.isPending || follow.isPending;
  const error = lookUp.error ?? save.error ?? follow.error;

  const change = (next: Partial<typeof where>) => {
    setWhere({ ...where, ...next });
    setFound(null);
    [lookUp, save, follow].forEach((mutation) => mutation.reset());
  };
  const submit = async (event: React.SyntheticEvent) => {
    event.preventDefault();
    if (!found) {
      lookUp.mutate(where, {
        onSuccess: (repository) => {
          const { url, ref, folder, entries } = repository;
          setFound(repository);
          setWhere({ ...where, url, ref, folder });
          setEntry(entries?.includes(entry) ? entry : repository.entry);
          if (!name.trim()) setName(repository.name);
        },
      });
      return;
    }
    try {
      let stored = playbook ?? created;
      if (!stored) {
        const { content, archive } = found;
        stored = await save.mutateAsync({
          input: {
            ...draft,
            name,
            content,
            archive: archive ?? '',
            entry: found.entry,
            changes: {},
          },
        });
        setCreated(stored);
      }
      onSaved(
        await follow.mutateAsync({
          id: stored.id,
          source: { ...where, entry, automatic: automatic && found.every > 0 },
        })
      );
    } catch {
      // The dialog shows the error.
    }
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={(event) => void submit(event)}>
        <DialogTitle>Follow a Git repository</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              autoFocus
              required
              label="Address"
              placeholder="https://github.com/owner/repository"
              helperText="The HTTPS address of the repository. SSH addresses don’t work."
              value={where.url}
              onChange={(event) => change({ url: event.target.value })}
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
              <TextField
                fullWidth
                label="Branch or tag"
                helperText="Empty for the default branch."
                value={where.ref}
                onChange={(event) => change({ ref: event.target.value })}
              />
              <TextField
                fullWidth
                label="Folder"
                helperText="Empty for the whole repository."
                value={where.folder}
                onChange={(event) => change({ folder: event.target.value })}
              />
            </Stack>
            {enabled && (
              <TextField
                select
                label="Access token"
                helperText="Private repositories need one. Add it on the Credentials page as a Git access token."
                value={where.credential_id ?? ''}
                onChange={(event) =>
                  change({ credential_id: event.target.value ? Number(event.target.value) : null })
                }
              >
                <MenuItem value="">None</MenuItem>
                {tokens.map((token) => (
                  <MenuItem key={token.id} value={token.id}>
                    {token.name}
                  </MenuItem>
                ))}
                {where.credential_id !== null &&
                  !tokens.some(({ id }) => id === where.credential_id) && (
                    <MenuItem value={where.credential_id}>A token of someone else</MenuItem>
                  )}
              </TextField>
            )}
            {found && (
              <>
                {found.warnings?.map((warning) => (
                  <Alert key={warning} severity="warning">
                    {warning}
                  </Alert>
                ))}
                {!playbook && (
                  <TextField
                    required
                    label="Name"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    slotProps={{ htmlInput: { maxLength: 255 } }}
                  />
                )}
                <TextField
                  select
                  label="Playbook"
                  helperText={`${found.files?.length ?? 0} files at commit ${found.commit.slice(0, 12)}`}
                  value={entry}
                  onChange={(event) => setEntry(event.target.value)}
                >
                  {found.entries?.map((path) => (
                    <MenuItem key={path} value={path}>
                      {path}
                    </MenuItem>
                  ))}
                </TextField>
                <FormControlLabel
                  control={
                    <Checkbox
                      checked={automatic && found.every > 0}
                      disabled={found.every === 0}
                      onChange={(event) => setAutomatic(event.target.checked)}
                    />
                  }
                  label={
                    found.every > 0
                      ? `Look for new commits every ${found.every} minutes`
                      : 'Agartha is set up not to look for new commits on its own'
                  }
                />
                <Alert severity="info">
                  Whoever can push to this branch changes what the playbook does
                  {automatic &&
                    found.every > 0 &&
                    ', also for scheduled jobs that use the latest version'}
                  .
                </Alert>
              </>
            )}
            {error && <Alert severity="error">{errorMessage(error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={!where.url.trim() || pending || (found !== null && (!entry || !name.trim()))}
          >
            {found ? 'Follow' : 'Look up'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default SourceDialog;
