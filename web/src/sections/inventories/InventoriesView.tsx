import { Link } from 'react-router-dom';
import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import {
  listsDevices,
  type Inventory,
  useInventories,
  useDeleteInventory,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { runPath } from '../run/form.ts';
import { command } from '../playbooks/salt.ts';
import InventoryDialog from './InventoryDialog.tsx';
import SharingChips from '../teams/SharingChips.tsx';
import TransferButtons from '../transfer/TransferButtons.tsx';

const InventoriesView: React.FC = () => {
  const { data: inventories = [], error, isPending } = useInventories();
  const username = useSession().authUser?.username;
  const remove = useDeleteInventory();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<{ inventory?: Inventory; copy?: boolean } | null>(null);
  const [deleting, setDeleting] = useState<Inventory | null>(null);
  const wanted = search.trim().toLowerCase();
  const rows = inventories.filter(({ name, description, tgt, owner }) =>
    [name, description, tgt, owner].some((text) => text.toLowerCase().includes(wanted))
  );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Inventories</Typography>
        <Stack direction="row" spacing={1}>
          <TransferButtons />
          <Button variant="outlined" component={Link} to="/devices/new">
            New device list
          </Button>
          <Button variant="contained" onClick={() => setEditing({})}>
            New inventory
          </Button>
        </Stack>
      </Stack>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Named groups of minions for commands, playbooks and rollouts. Jobs that use an inventory
        follow its changes. A device list holds what Ansible manages without a minion, such as
        Raspberry Pis. An inventory grants no access: Salt still decides who can run what where.{' '}
        <HelpLink to="devices">More about devices</HelpLink>
      </Typography>
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {isPending && <CircularProgress color="success" />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {inventories.length > 0 ? 'No inventories match.' : 'Nothing saved yet.'}
        </Typography>
      )}
      {rows.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Inventories">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Target</TableCell>
                <TableCell>Used by</TableCell>
                <TableCell>Owner</TableCell>
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((inventory) => (
                <TableRow key={inventory.id}>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    {inventory.name}
                    {inventory.description && (
                      <Typography
                        variant="body2"
                        sx={{ color: 'text.secondary', whiteSpace: 'pre-line' }}
                      >
                        {inventory.description}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    {listsDevices(inventory) && inventory.smart ? (
                      <>
                        Smart list from runner <code>{inventory.tgt}</code>
                      </>
                    ) : listsDevices(inventory) ? (
                      <>
                        {inventory.device_count}{' '}
                        {inventory.device_count === 1 ? 'device' : 'devices'} from runner{' '}
                        <code>{inventory.tgt}</code>
                      </>
                    ) : (
                      <>
                        <code>{inventory.tgt}</code> ({inventory.tgtType})
                      </>
                    )}
                  </TableCell>
                  <TableCell>
                    {inventory.used_by} {inventory.used_by === 1 ? 'job' : 'jobs'}
                    {inventory.used_by_trees > 0 && `, ${inventory.used_by_trees} states or pillar`}
                  </TableCell>
                  <TableCell>
                    {inventory.owner}
                    <SharingChips
                      shared={inventory.shared}
                      teams={inventory.teams}
                      editedBy={inventory.edited_by}
                    />
                  </TableCell>
                  <TableCell>
                    {listsDevices(inventory) && (
                      <Button size="small" component={Link} to={`/devices/${inventory.id}`}>
                        {inventory.editable ? 'Edit' : 'Show'}
                      </Button>
                    )}
                    {!listsDevices(inventory) && (
                      <Button
                        size="small"
                        component={Link}
                        to={runPath(
                          command({
                            tgt: String(inventory.id),
                            tgtType: 'inventory',
                            fun: 'test.ping',
                          })
                        )}
                      >
                        Open in Run
                      </Button>
                    )}
                    {!listsDevices(inventory) && inventory.owner !== username && (
                      <Button size="small" onClick={() => setEditing({ inventory, copy: true })}>
                        Copy
                      </Button>
                    )}
                    {!listsDevices(inventory) && inventory.editable && (
                      <Button size="small" onClick={() => setEditing({ inventory })}>
                        Edit
                      </Button>
                    )}
                    {inventory.manageable && (
                      <Button size="small" color="error" onClick={() => setDeleting(inventory)}>
                        Delete
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      {editing && <InventoryDialog {...editing} onClose={() => setEditing(null)} />}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          action="Delete"
          color="error"
          disabled={remove.isPending}
          onClose={() => {
            remove.reset();
            setDeleting(null);
          }}
          onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        >
          <Typography>
            {deleting.used_by > 0 &&
              `${deleting.used_by === 1 ? 'One saved job uses it and won’t' : `${deleting.used_by} saved jobs use it and won’t`} run until they get another target. `}
            {deleting.used_by_trees > 0 &&
              'States and pillar written in Agartha that use it keep its last target. '}
            This can’t be undone.
          </Typography>
          {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default InventoriesView;
