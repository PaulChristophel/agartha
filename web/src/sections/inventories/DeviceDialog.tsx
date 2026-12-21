import React, { useState } from 'react';

import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { Device } from 'src/hooks/inventories/useInventories.ts';

import VariablesField from './VariablesField.tsx';
import { NAME, sameAddress } from './deviceList.ts';
import { readVariables, variablesText } from './variables.ts';

interface DeviceDialogProps {
  device?: Device;
  /** The names of the other devices. */
  taken: string[];
  /** The groups to choose from. */
  groups: string[];
  onSave: (device: Device) => void;
  onClose: () => void;
}

/** Adds or changes a device. Nothing is stored before the inventory is saved. */
const DeviceDialog: React.FC<DeviceDialogProps> = ({ device, taken, groups, onSave, onClose }) => {
  const [name, setName] = useState(device?.name ?? '');
  const [address, setAddress] = useState(device?.address ?? '');
  const [port, setPort] = useState(device?.port ? String(device.port) : '');
  const [user, setUser] = useState(device?.user ?? '');
  const [chosen, setChosen] = useState(device?.groups ?? []);
  const [groupText, setGroupText] = useState('');
  const [text, setText] = useState(variablesText(device?.variables));

  const { variables, error } = readVariables(text);
  const nameProblem =
    (name !== '' && !NAME.test(name) && 'Use letters, digits, dots, dashes and underscores.') ||
    (taken.includes(name) && 'There is a device with this name.');
  const portValid = port === '' || (/^\d+$/.test(port) && +port > 0 && +port < 65536);
  const groupsValid = chosen.every((group) => NAME.test(group));

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    const changed: Device = {
      name,
      address: address.trim(),
      port: Number(port),
      user: user.trim(),
      groups: chosen,
      variables,
    };
    // Another address is another device, whose key nobody has seen yet.
    if (device?.host_keys && sameAddress(device, changed)) changed.host_keys = device.host_keys;
    onSave(changed);
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{device ? `Change ${device.name}` : 'Add device'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              autoFocus
              required
              label="Name"
              value={name}
              error={Boolean(nameProblem)}
              helperText={nameProblem || 'How playbooks and results call it.'}
              onChange={(event) => setName(event.target.value.trim())}
            />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
              <TextField
                label="Address"
                value={address}
                helperText="Host name or IP address. Empty uses the name."
                onChange={(event) => setAddress(event.target.value)}
                sx={{ flex: 2 }}
              />
              <TextField
                label="Port"
                value={port}
                placeholder="22"
                error={!portValid}
                onChange={(event) => setPort(event.target.value.trim())}
                sx={{ flex: 1 }}
                slotProps={{ htmlInput: { inputMode: 'numeric' }, inputLabel: { shrink: true } }}
              />
            </Stack>
            <TextField
              label="User"
              value={user}
              helperText="Empty uses the user of the credentials."
              onChange={(event) => setUser(event.target.value)}
              slotProps={{ htmlInput: { autoComplete: 'off' } }}
            />
            <Autocomplete
              multiple
              freeSolo
              options={groups}
              value={chosen}
              inputValue={groupText}
              onInputChange={(_event, value) => setGroupText(value)}
              onChange={(_event, value) =>
                setChosen(value.map((group) => group.trim()).filter(Boolean))
              }
              renderInput={(params) => (
                <TextField
                  {...params}
                  label="Groups"
                  error={!groupsValid}
                  helperText={
                    groupText.trim()
                      ? 'Press Enter to add this group.'
                      : 'Playbooks choose devices by their groups.'
                  }
                />
              )}
            />
            <VariablesField label="Variables" value={text} onChange={setText} />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={
              !name ||
              Boolean(nameProblem) ||
              !portValid ||
              !groupsValid ||
              Boolean(groupText.trim()) ||
              Boolean(error)
            }
          >
            {device ? 'Change' : 'Add'}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default DeviceDialog;
