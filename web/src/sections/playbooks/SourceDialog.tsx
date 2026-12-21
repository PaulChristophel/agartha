import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import {
  type Repository,
  useSavePlaybook,
  usePlaybookSource,
  type PlaybookInput,
  type PlaybookDetail,
  useLookUpRepository,
} from 'src/hooks/playbooks/usePlaybooks.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import HostKeyCheck from '../git/HostKeyCheck.tsx';
import AutomaticField from '../git/AutomaticField.tsx';
import RepositoryFields from '../git/RepositoryFields.tsx';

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
  // The key of an SSH server has to be checked once.
  const [trusted, setTrusted] = useState(false);
  const lookUp = useLookUpRepository();
  const save = useSavePlaybook();
  const follow = usePlaybookSource();
  const newKey = Boolean(found?.host_key) && found?.host_key !== current?.host_key;
  const pending = lookUp.isPending || save.isPending || follow.isPending;
  const error = lookUp.error ?? save.error ?? follow.error;

  const change = (next: Partial<typeof where>) => {
    setWhere({ ...where, ...next });
    setFound(null);
    setTrusted(false);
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
          source: {
            ...where,
            entry,
            host_key: found.host_key,
            automatic: automatic && found.every > 0,
          },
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
            <RepositoryFields value={where} onChange={change}>
              <TextField
                fullWidth
                label="Folder"
                helperText="Empty for the whole repository."
                value={where.folder}
                onChange={(event) => change({ folder: event.target.value })}
              />
            </RepositoryFields>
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
                <AutomaticField every={found.every} checked={automatic} onChange={setAutomatic} />
                {newKey && (
                  <HostKeyCheck
                    fingerprint={found.fingerprint}
                    changed={Boolean(current?.host_key) && current?.url === found.url}
                    checked={trusted}
                    onChange={setTrusted}
                  />
                )}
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
            disabled={
              !where.url.trim() ||
              pending ||
              (found !== null && (!entry || !name.trim() || (newKey && !trusted)))
            }
          >
            {found ? 'Follow' : 'Look up'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default SourceDialog;
