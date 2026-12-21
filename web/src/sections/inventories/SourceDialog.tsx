import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import {
  type Inventory,
  useSaveInventory,
  useInventorySource,
  useLookUpInventory,
  type InventoryInput,
  type InventoryRepository,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { withoutKeyFiles } from './deviceList.ts';
import KeyFilesChoice from './KeyFilesChoice.tsx';
import HostKeyCheck from '../git/HostKeyCheck.tsx';
import AutomaticField from '../git/AutomaticField.tsx';
import RepositoryFields from '../git/RepositoryFields.tsx';

interface SourceDialogProps {
  /** Without a stored list, the dialog creates one. */
  inventory?: Inventory;
  /** What a new list starts with. */
  draft: InventoryInput;
  onSaved: (inventory: Inventory) => void;
  onClose: () => void;
}

/** Makes a device list follow an Ansible inventory in a Git repository. */
const SourceDialog: React.FC<SourceDialogProps> = ({ inventory, draft, onSaved, onClose }) => {
  const current = inventory?.source;
  const [where, setWhere] = useState({
    url: current?.url ?? '',
    ref: current?.ref ?? '',
    file: current?.file ?? '',
    credential_id: current?.credential_id ?? null,
  });
  const [found, setFound] = useState<InventoryRepository | null>(null);
  const [name, setName] = useState(draft.name);
  const [runner, setRunner] = useState(draft.tgt);
  const [keepPaths, setKeepPaths] = useState(current?.keep_key_files ?? false);
  const [automatic, setAutomatic] = useState(current?.automatic ?? true);
  // The key of an SSH server has to be checked once.
  const [trusted, setTrusted] = useState(false);
  // It stays if only following fails, so that a second try doesn't create another one.
  const [created, setCreated] = useState<Inventory>();
  const lookUp = useLookUpInventory();
  const save = useSaveInventory();
  const follow = useInventorySource();
  const pending = lookUp.isPending || save.isPending || follow.isPending;
  const error = lookUp.error ?? save.error ?? follow.error;
  const devices = found?.devices;
  const newKey = Boolean(found?.host_key) && found?.host_key !== current?.host_key;
  const replaced = inventory && !current ? (inventory.devices?.devices.length ?? 0) : 0;

  const change = (next: Partial<typeof where>) => {
    setWhere({ ...where, ...next });
    setFound(null);
    setTrusted(false);
    [lookUp, save, follow].forEach((mutation) => mutation.reset());
  };
  const submit = async (event: React.SyntheticEvent) => {
    event.preventDefault();
    if (!found || !devices) {
      lookUp.mutate(where, {
        onSuccess: (repository) => {
          const { url, ref, file } = repository;
          setFound(repository);
          setWhere({ ...where, url, ref, file });
        },
      });
      return;
    }
    try {
      let stored = inventory ?? created;
      if (!stored) {
        const input = {
          ...draft,
          name,
          tgt: runner.trim(),
          devices: keepPaths ? devices : withoutKeyFiles(devices),
        };
        stored = (await save.mutateAsync({ input })).data;
        setCreated(stored);
      }
      onSaved(
        await follow.mutateAsync({
          id: stored.id,
          source: {
            ...where,
            host_key: found.host_key,
            keep_key_files: keepPaths,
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
              <Autocomplete
                freeSolo
                fullWidth
                options={found?.files ?? []}
                value={where.file}
                inputValue={where.file}
                onInputChange={(_, file) => {
                  if (file !== where.file) change({ file });
                }}
                renderInput={(params) => (
                  <TextField
                    {...params}
                    label="Inventory file"
                    helperText="Such as inventory/hosts. Empty to look for one."
                  />
                )}
              />
            </RepositoryFields>
            {found && !devices && (
              <Alert severity="warning">
                No file looks like an Ansible inventory. Enter the path of one.
              </Alert>
            )}
            {found && devices && (
              <>
                <Alert severity="info">
                  Found {devices.devices.length}{' '}
                  {devices.devices.length === 1 ? 'device' : 'devices'} in {found.file} at commit{' '}
                  {found.commit.slice(0, 12)}:{' '}
                  {devices.devices
                    .slice(0, 10)
                    .map((device) => device.name)
                    .join(', ')}
                  {devices.devices.length > 10 && ', …'}.
                </Alert>
                {replaced > 0 && (
                  <Alert severity="warning">
                    They replace all devices in the list now ({replaced}). Devices with the same
                    name and address keep their trusted SSH keys.
                  </Alert>
                )}
                {found.warnings.length > 0 && (
                  <Alert severity="warning">
                    {found.warnings.map((warning) => (
                      <div key={warning}>{warning}</div>
                    ))}
                  </Alert>
                )}
                <KeyFilesChoice paths={found.key_files} keep={keepPaths} onChange={setKeepPaths} />
                {!inventory && (
                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                    <TextField
                      required
                      fullWidth
                      label="Name"
                      value={name}
                      onChange={(event) => setName(event.target.value)}
                      slotProps={{ htmlInput: { maxLength: 255 } }}
                    />
                    <TextField
                      required
                      fullWidth
                      label="Runner"
                      helperText="The ID of the minion that runs Ansible."
                      value={runner}
                      onChange={(event) => setRunner(event.target.value)}
                    />
                  </Stack>
                )}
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
                  Whoever can push to this branch decides which devices playbooks run on, and with
                  which variables.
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
              (Boolean(devices) && (!name.trim() || !runner.trim() || (newKey && !trusted)))
            }
          >
            {devices ? 'Follow' : 'Look up'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default SourceDialog;
