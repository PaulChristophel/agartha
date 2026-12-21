import React, { useState } from 'react';

import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { MinionGroup } from 'src/hooks/inventories/useInventories.ts';

import VariablesField from './VariablesField.tsx';
import { readVariables, variablesText } from './variables.ts';

const NAME = /^\w[\w.-]*$/;

interface MinionGroupDialogProps {
  group?: MinionGroup;
  /** The names of the other groups. */
  taken: string[];
  onSave: (group: MinionGroup) => void;
  onClose: () => void;
}

/** Puts minions into an Ansible group and gives them variables. */
const MinionGroupDialog: React.FC<MinionGroupDialogProps> = ({ group, taken, onSave, onClose }) => {
  const [name, setName] = useState(group?.name ?? '');
  const [minions, setMinions] = useState(group?.minions?.join(', ') ?? '');
  const [text, setText] = useState(variablesText(group?.variables));
  const { variables, error } = readVariables(text);
  const wanted = name.trim();
  const isTaken = taken.includes(wanted);
  const invalid = wanted !== '' && (isTaken || !NAME.test(wanted));
  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>{group ? `Group ${group.name}` : 'New group'}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          <TextField
            autoFocus
            required
            label="Name"
            value={name}
            error={invalid}
            helperText={
              isTaken
                ? 'There is already a group of this name.'
                : 'As playbooks name it after “hosts”. Use letters, digits, dots, dashes and underscores.'
            }
            onChange={(event) => setName(event.target.value)}
          />
          <TextField
            label="Minions"
            placeholder="web*, db1"
            value={minions}
            helperText="Minion IDs, separated by commas. They can hold the wildcards *, ? and []. Empty means all minions of the inventory."
            onChange={(event) => setMinions(event.target.value)}
            slotProps={{ inputLabel: { shrink: true } }}
          />
          <VariablesField label="Variables of this group" value={text} onChange={setText} />
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        <Button
          variant="contained"
          disabled={!wanted || invalid || Boolean(error)}
          onClick={() =>
            onSave({ name: wanted, minions: minions.split(/[\s,]+/).filter(Boolean), variables })
          }
        >
          {group ? 'Change' : 'Add'}
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default MinionGroupDialog;
