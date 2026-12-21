import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import LinearProgress from '@mui/material/LinearProgress';
import DialogContentText from '@mui/material/DialogContentText';

import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';
import {
  type Inventory,
  usePluginLookup,
  useSaveInventory,
  useInventorySource,
  type InventoryInput,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import CredentialPicker from '../credentials/CredentialPicker.tsx';
import { EXAMPLES, INTERVALS, every as describe } from './plugins.ts';

interface PluginDialogProps {
  /** Without a stored list, the dialog creates one. */
  inventory?: Inventory;
  /** What a new list starts with. */
  draft: InventoryInput;
  onSaved: (inventory: Inventory) => void;
  onClose: () => void;
}

/** Fills a device list with what an inventory plugin of Ansible finds. */
const PluginDialog: React.FC<PluginDialogProps> = ({ inventory, draft, onSaved, onClose }) => {
  const current = inventory?.source?.plugin ? inventory.source : undefined;
  const [plugin, setPlugin] = useState({
    config: current?.config ?? '',
    runner: current?.runner ?? draft.tgt,
    credentials: current?.credentials ?? [],
    keep: current?.keep ?? [],
  });
  const [name, setName] = useState(draft.name);
  const [minutes, setMinutes] = useState(
    current && !current.automatic ? 0 : current?.minutes || 60
  );
  // It stays if only following fails, so that a second try doesn't create another one.
  const [created, setCreated] = useState<Inventory>();
  const { data: enabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, enabled);
  const lookUp = usePluginLookup();
  const save = useSaveInventory();
  const follow = useInventorySource();
  const found = lookUp.data;
  const pending = lookUp.isPending || save.isPending || follow.isPending;
  const error = lookUp.error ?? save.error ?? follow.error;
  const example = EXAMPLES.find(({ config }) => {
    const [first] = config.split('\n');
    return plugin.config.includes(first);
  });
  const replaced = inventory && !current ? (inventory.devices?.devices.length ?? 0) : 0;

  const change = (next: Partial<typeof plugin>) => {
    setPlugin({ ...plugin, ...next });
    [lookUp, save, follow].forEach((mutation) => mutation.reset());
  };
  const submit = async (event: React.SyntheticEvent) => {
    event.preventDefault();
    const input = { ...plugin, runner: plugin.runner.trim() };
    if (!found) {
      lookUp.mutate(input);
      return;
    }
    const { devices } = found;
    try {
      let stored = inventory ?? created;
      if (!stored) {
        const tgt = draft.tgt || input.runner;
        stored = (await save.mutateAsync({ input: { ...draft, name, tgt, devices } })).data;
        setCreated(stored);
      }
      const automatic = found.automatic && minutes > 0;
      onSaved(
        await follow.mutateAsync({
          id: stored.id,
          source: { ...input, devices, automatic, minutes: automatic ? minutes : 0 },
        })
      );
    } catch {
      // The dialog shows the error.
    }
  };

  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <form onSubmit={(event) => void submit(event)}>
        <DialogTitle>Fill from another system</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <DialogContentText variant="body2">
              A runner asks NetBox, VMware, a cloud or anything else that Ansible has an inventory
              plugin for. The configuration is the same as for Ansible itself and for Tower.
            </DialogContentText>
            <TextField
              select
              label="Start with an example"
              value=""
              onChange={(event) => change({ config: EXAMPLES[Number(event.target.value)].config })}
            >
              {EXAMPLES.map(({ label }, index) => (
                <MenuItem key={label} value={index}>
                  {label}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              required
              multiline
              minRows={6}
              maxRows={20}
              label="Configuration of the plugin"
              placeholder="plugin: netbox.netbox.nb_inventory"
              helperText="YAML. Everyone who can use the list sees it, so leave secrets out."
              value={plugin.config}
              onChange={(event) => change({ config: event.target.value })}
              slotProps={{
                htmlInput: { spellCheck: false, style: { fontFamily: 'monospace' } },
                inputLabel: { shrink: true },
              }}
            />
            <TextField
              required
              label="Runner that asks"
              helperText="The ID of the minion that runs the plugin. It needs Ansible with the plugin, and access to the other system."
              value={plugin.runner}
              onChange={(event) => change({ runner: event.target.value })}
            />
            {enabled && (
              <>
                <CredentialPicker
                  credentials={credentials.filter(({ kind }) =>
                    ['secret_variables', 'git_token'].includes(kind)
                  )}
                  value={plugin.credentials}
                  onChange={(ids) => change({ credentials: ids })}
                />
                <Alert severity="info">
                  The plugin gets secret variables as environment variables.
                  {example?.secrets && ` For ${example.label}, name them ${example.secrets}.`}
                </Alert>
              </>
            )}
            <Autocomplete
              multiple
              freeSolo
              options={[] as string[]}
              value={plugin.keep}
              onChange={(_, keep) => change({ keep: keep.map((item) => item.trim()) })}
              renderInput={(params) => (
                <TextField
                  {...params}
                  label="Variables to keep"
                  helperText="Press Enter after each. Wildcards such as net_* work. Empty keeps all. Those that start with ansible_ always stay."
                />
              )}
            />
            {lookUp.isPending && (
              <>
                <LinearProgress aria-label="Running the plugin" />
                <DialogContentText variant="body2">
                  The runner asks. That can take some minutes.
                </DialogContentText>
              </>
            )}
            {found && (
              <>
                <Alert severity="success">
                  Found {found.devices.devices.length}{' '}
                  {found.devices.devices.length === 1 ? 'device' : 'devices'}:{' '}
                  {found.devices.devices
                    .slice(0, 10)
                    .map((device) => device.name)
                    .join(', ')}
                  {found.devices.devices.length > 10 && ', …'}
                </Alert>
                {replaced > 0 && (
                  <Alert severity="warning">
                    They replace all devices in the list now ({replaced}). Devices with the same
                    name and address keep their trusted SSH keys.
                  </Alert>
                )}
                {(found.warnings.length > 0 || found.left_out.length > 0) && (
                  <Alert severity="warning">
                    {found.left_out.length > 0 && (
                      <div>Left out passwords: {found.left_out.join(', ')}.</div>
                    )}
                    {found.warnings.map((warning) => (
                      <div key={warning}>{warning}</div>
                    ))}
                  </Alert>
                )}
                {!inventory && (
                  <TextField
                    required
                    label="Name of the list"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    slotProps={{ htmlInput: { maxLength: 255 } }}
                  />
                )}
                <TextField
                  select
                  label="Look for changes"
                  value={found.automatic ? minutes : 0}
                  disabled={!found.automatic}
                  helperText={
                    found.automatic
                      ? 'Agartha signs in to Salt as you for that.'
                      : 'Agartha is set up not to look for changes on its own.'
                  }
                  onChange={(event) => setMinutes(Number(event.target.value))}
                >
                  <MenuItem value={0}>only by hand</MenuItem>
                  {INTERVALS.map(([value, label]) => (
                    <MenuItem key={value} value={value}>
                      {label}
                    </MenuItem>
                  ))}
                  {minutes > 0 && !INTERVALS.some(([value]) => value === minutes) && (
                    <MenuItem value={minutes}>{describe(minutes)}</MenuItem>
                  )}
                </TextField>
                <Alert severity="info">
                  Whoever can change entries in the other system decides which devices playbooks run
                  on.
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
              !plugin.config.trim() ||
              !plugin.runner.trim() ||
              pending ||
              (Boolean(found) && !name.trim())
            }
          >
            {found ? 'Follow' : 'Look up'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default PluginDialog;
