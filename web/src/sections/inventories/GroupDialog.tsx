import React, { useState } from 'react';

import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { DeviceGroup } from 'src/hooks/inventories/useInventories.ts';

import VariablesField from './VariablesField.tsx';
import { readVariables, variablesText } from './variables.ts';

interface GroupDialogProps {
  group: DeviceGroup;
  /** The other groups. */
  groups: string[];
  onSave: (group: DeviceGroup) => void;
  onClose: () => void;
}

/** Changes what a group of devices has in common. */
const GroupDialog: React.FC<GroupDialogProps> = ({ group, groups, onSave, onClose }) => {
  const [children, setChildren] = useState(group.children ?? []);
  const [text, setText] = useState(variablesText(group.variables));
  const { variables, error } = readVariables(text);
  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Group {group.name}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          <VariablesField
            label="Variables of the devices in this group"
            value={text}
            onChange={setText}
          />
          <Autocomplete
            multiple
            options={groups}
            value={children}
            onChange={(_event, value) => setChildren(value)}
            renderInput={(params) => (
              <TextField
                {...params}
                label="Groups inside this one"
                helperText="Their devices belong to this group too."
              />
            )}
          />
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        <Button
          variant="contained"
          disabled={Boolean(error)}
          onClick={() => onSave({ name: group.name, variables, children })}
        >
          Change
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default GroupDialog;
