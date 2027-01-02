import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { Sharing } from 'src/hooks/teams/useTeams.ts';
import {
  type Inventory,
  type MinionGroup,
  useSaveInventory,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import TargetFields from './TargetFields.tsx';
import VariablesField from './VariablesField.tsx';
import SharingFields from '../teams/SharingFields.tsx';
import MinionGroupDialog from './MinionGroupDialog.tsx';
import { readVariables, variablesText } from './variables.ts';

interface InventoryDialogProps {
  /** An existing inventory to change. */
  inventory?: Inventory;
  /** Whether to save it as a new one. */
  copy?: boolean;
  onClose: () => void;
}

const InventoryDialog: React.FC<InventoryDialogProps> = ({ inventory, copy = false, onClose }) => {
  const [name, setName] = useState(inventory ? `${inventory.name}${copy ? ' copy' : ''}` : '');
  const [description, setDescription] = useState(inventory?.description ?? '');
  const [target, setTarget] = useState({
    tgt: inventory?.tgt ?? '',
    tgtType: inventory?.tgtType ?? 'glob',
  });
  const [sharing, setSharing] = useState<Sharing>({
    shared: (!copy && inventory?.shared) ?? false,
    teams: (!copy && inventory?.teams) || [],
  });
  const [text, setText] = useState(variablesText(inventory?.ansible?.variables));
  const [groups, setGroups] = useState<MinionGroup[]>(inventory?.ansible?.groups ?? []);
  // The place of the group to change, or that of a new one.
  const [editing, setEditing] = useState<number | null>(null);
  const { variables, error } = readVariables(text);
  const save = useSaveInventory();
  const changes = !copy && inventory && inventory.used_by > 0;

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    save.mutate(
      {
        id: copy ? undefined : inventory?.id,
        input: { name, description, ...target, ansible: { variables, groups }, ...sharing },
      },
      { onSuccess: onClose }
    );
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{inventory && !copy ? 'Edit inventory' : 'New inventory'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              Gives a target a name, so that jobs can share it. To name minions one by one, choose
              list and separate them with commas.
            </Typography>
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
            <TargetFields {...target} inventories={false} onChange={setTarget} />
            <Box>
              <Typography variant="subtitle2">Ansible groups</Typography>
              <Typography variant="body2" sx={{ color: 'text.secondary', mb: 1 }}>
                Playbooks that run on this inventory find its minions in these groups.
              </Typography>
              <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', gap: 1 }}>
                {groups.map((group, index) => (
                  <Chip
                    key={group.name}
                    label={`${group.name}: ${group.minions?.join(', ') || 'all minions'}`}
                    onClick={() => setEditing(index)}
                    onDelete={() => setGroups(groups.filter((other) => other !== group))}
                  />
                ))}
                <Button size="small" onClick={() => setEditing(groups.length)}>
                  Add group
                </Button>
              </Stack>
            </Box>
            <VariablesField label="Ansible variables" value={text} onChange={setText} />
            <SharingFields
              value={sharing}
              disabled={!copy && inventory?.manageable === false}
              onChange={setSharing}
            />
            {sharing.shared && (
              <Alert severity="info">
                Everyone with Salt access can use it, with their own Salt permissions. Only you,
                superusers and teams with that role can change it.
              </Alert>
            )}
            {!copy && inventory?.edited_by && (
              <Alert severity="warning">
                {inventory.edited_by} changed the target, the variables or the groups. Schedules,
                webhooks and API tokens can use the inventory again once the owner has checked and
                saved it.
              </Alert>
            )}
            {changes && (
              <Alert severity="warning">
                {inventory.used_by === 1
                  ? 'One saved job uses this inventory and follows the change.'
                  : `${inventory.used_by} saved jobs use this inventory and follow the change.`}
              </Alert>
            )}
            {!copy && inventory && inventory.used_by_trees > 0 && (
              <Alert severity="warning">
                States or pillar written in Agartha use this inventory. They follow the change if
                your Salt permissions cover the new target, and keep the old one otherwise.
              </Alert>
            )}
            {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={!name.trim() || !target.tgt.trim() || Boolean(error) || save.isPending}
          >
            Save
          </Button>
        </DialogActions>
      </form>
      {editing !== null && (
        <MinionGroupDialog
          group={groups[editing]}
          taken={groups.filter((_, index) => index !== editing).map((group) => group.name)}
          onSave={(group) => {
            setGroups([...groups.slice(0, editing), group, ...groups.slice(editing + 1)]);
            setEditing(null);
          }}
          onClose={() => setEditing(null)}
        />
      )}
    </Dialog>
  );
};

export default InventoryDialog;
