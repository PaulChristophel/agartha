import React, { useState } from 'react';
import { Link, useParams, useNavigate } from 'react-router-dom';

import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import ToggleButton from '@mui/material/ToggleButton';
import TableContainer from '@mui/material/TableContainer';
import FormHelperText from '@mui/material/FormHelperText';
import TablePagination from '@mui/material/TablePagination';
import FormControlLabel from '@mui/material/FormControlLabel';
import CircularProgress from '@mui/material/CircularProgress';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import type { Sharing } from 'src/hooks/teams/useTeams.ts';
import {
  DEVICES,
  type Device,
  useInventory,
  type Inventory,
  type DeviceList,
  useSaveInventory,
  type DeviceGroup,
  type SmartFilter,
  useDeviceStatuses,
  type DeviceStatus,
  useInventorySource,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import HelpLink from 'src/components/HelpLink.tsx';

import { every } from './plugins.ts';
import { runPath } from '../run/form.ts';
import GroupDialog from './GroupDialog.tsx';
import FactsDialog from './FactsDialog.tsx';
import LastPlaybook from './LastPlaybook.tsx';
import AdHocCommand from './AdHocCommand.tsx';
import PluginDialog from './PluginDialog.tsx';
import SourceDialog from './SourceDialog.tsx';
import DeviceDialog from './DeviceDialog.tsx';
import { command } from '../playbooks/salt.ts';
import { merge, groupsOf } from './deviceList.ts';
import ConnectionTest from './ConnectionTest.tsx';
import VariablesField from './VariablesField.tsx';
import SourceStatus from '../git/SourceStatus.tsx';
import { emptyFilter, withoutNulls } from './smart.ts';
import SharingFields from '../teams/SharingFields.tsx';
import SmartFilterFields from './SmartFilterFields.tsx';
import ImportDevicesDialog from './ImportDevicesDialog.tsx';
import { readVariables, variablesText } from './variables.ts';

const PER_PAGE = 25;

/** Shows and changes an inventory that lists devices. */
const DevicesForm: React.FC<{ stored?: Inventory }> = ({ stored }) => {
  const navigate = useNavigate();
  const [name, setName] = useState(stored?.name ?? '');
  const [description, setDescription] = useState(stored?.description ?? '');
  const [runner, setRunner] = useState(stored?.tgt ?? '');
  const [list, setList] = useState<DeviceList>(stored?.devices ?? { devices: [] });
  const [text, setText] = useState(variablesText(stored?.devices?.variables));
  const [sharing, setSharing] = useState<Sharing>({
    shared: stored?.shared ?? false,
    teams: stored?.teams ?? [],
  });
  const [saltSsh, setSaltSsh] = useState(stored?.saltSsh ?? false);
  const [maxRuns, setMaxRuns] = useState(stored?.max_runs ? String(stored.max_runs) : '');
  const maxRunsValid = maxRuns === '' || (/^\d+$/.test(maxRuns) && Number(maxRuns) <= 1000);
  const superuser = useSession().authUser?.is_superuser === true;
  const [changed, setChanged] = useState(!stored);
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(0);
  const [editing, setEditing] = useState<{ device?: Device } | null>(null);
  const [group, setGroup] = useState<DeviceGroup | null>(null);
  const [importing, setImporting] = useState(false);
  const [facts, setFacts] = useState<DeviceStatus | null>(null);
  const [smart, setSmart] = useState<SmartFilter | null>(
    stored?.smart ? { ...emptyFilter(), ...withoutNulls(stored.smart) } : null
  );
  const [smartValid, setSmartValid] = useState(true);
  const statuses = useDeviceStatuses(String(stored?.id ?? ''), stored !== undefined);
  const statusOf = new Map((statuses.data ?? []).map((status) => [status.host, status]));
  const save = useSaveInventory();
  const [following, setFollowing] = useState<'git' | 'plugin' | null>(null);
  const follow = useInventorySource();
  const editable = stored?.editable ?? true;
  const source = stored?.source;
  // The devices themselves are changed where they come from then.
  const listEditable = editable && !source;

  // Wraps the setters, so that every change can be saved.
  const change =
    <T,>(set: (value: T) => void) =>
    (value: T) => {
      set(value);
      setChanged(true);
    };
  const changeList = change(setList);
  const { variables, error } = readVariables(text);
  const wanted = search.trim().toLowerCase();
  const rows = list.devices.filter((device) =>
    [device.name, device.address, device.user, ...(device.groups ?? [])].some((value) =>
      value?.toLowerCase().includes(wanted)
    )
  );
  const current = Math.min(page, Math.max(0, Math.ceil(rows.length / PER_PAGE) - 1));
  const groups = groupsOf(list);

  const store = (devices: DeviceList) =>
    save.mutate(
      {
        id: stored?.id,
        input: {
          name,
          description,
          tgt: runner.trim(),
          tgtType: DEVICES,
          ...(smart ? { smart } : { devices: source ? devices : { ...devices, variables } }),
          saltSsh: smart ? false : saltSsh,
          max_runs: Number(maxRuns),
          ...sharing,
        },
      },
      {
        onSuccess: ({ data }) => {
          setChanged(false);
          if (!stored) navigate(`/devices/${data.id}`, { replace: true });
        },
      }
    );

  const followed = {
    inventory: stored,
    draft: {
      name,
      description,
      tgt: runner.trim(),
      tgtType: DEVICES,
      devices: list,
      saltSsh,
      max_runs: Number(maxRuns),
      ...sharing,
    },
    onClose: () => setFollowing(null),
    onSaved: ({ id }: Inventory) => {
      setFollowing(null);
      if (!stored) navigate(`/devices/${id}`, { replace: true });
    },
  };

  return (
    <Stack spacing={3}>
      <Typography variant="h4">{stored ? stored.name : 'New device list'}</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        For devices that Ansible manages without a Salt minion, such as Raspberry Pis. Ansible runs
        on a runner: a minion that has Ansible and reaches the devices over the network. Playbooks
        find the devices under “From a runner”. For devices without SSH, such as an Arduino on a USB
        port, add the computer that updates them.{' '}
        <HelpLink to="devices#set-up-a-runner">How to set up a runner</HelpLink>
      </Typography>
      {stored?.edited_by && (
        <Alert severity="warning">
          {stored.edited_by} changed the devices. Schedules, webhooks and API tokens can use them
          again once the owner has checked and saved the list.
        </Alert>
      )}
      <Stack spacing={2} component={Paper} sx={{ p: 2 }}>
        <TextField
          required
          label="Name"
          value={name}
          disabled={!editable}
          onChange={(event) => change(setName)(event.target.value)}
          slotProps={{ htmlInput: { maxLength: 255 } }}
        />
        <TextField
          required
          label="Runner"
          value={runner}
          disabled={!editable}
          helperText="The ID of one minion. Whoever runs playbooks needs Salt’s permission to run commands there. That lets them read the credentials used on it, so give every group its own runner."
          onChange={(event) => change(setRunner)(event.target.value)}
        />
        <TextField
          label="Playbooks at once"
          value={maxRuns}
          disabled={!editable}
          error={!maxRunsValid}
          helperText={
            maxRunsValid
              ? 'While the runner works on this many playbooks, from whatever lists, more on this list wait. Empty for no limit.'
              : 'A whole number up to 1000, or empty for no limit.'
          }
          onChange={(event) => change(setMaxRuns)(event.target.value.trim())}
          slotProps={{ htmlInput: { inputMode: 'numeric' } }}
        />
        <TextField
          multiline
          label="Description"
          value={description}
          disabled={!editable}
          onChange={(event) => change(setDescription)(event.target.value)}
        />
        <SharingFields
          value={sharing}
          disabled={stored?.manageable === false}
          onChange={change(setSharing)}
        />
        {!stored && (
          <ToggleButtonGroup
            exclusive
            size="small"
            aria-label="Kind of list"
            value={smart ? 'smart' : 'listed'}
            onChange={(_event, kind: string | null) => {
              if (kind) change(setSmart)(kind === 'smart' ? emptyFilter() : null);
            }}
          >
            <ToggleButton value="listed">Devices listed here</ToggleButton>
            <ToggleButton value="smart">Chosen from other lists</ToggleButton>
          </ToggleButtonGroup>
        )}
        {!smart && (superuser || saltSsh) && (
          <div>
            <FormControlLabel
              control={
                <Switch
                  checked={saltSsh}
                  disabled={!superuser || !editable}
                  onChange={(event) => change(setSaltSsh)(event.target.checked)}
                />
              }
              label="Offer to salt-ssh"
            />
            <FormHelperText>
              The Salt master can then reach these devices with salt-ssh, by their names. It signs
              in with its own SSH key, so only superusers can switch this on and change the list
              while it is on. Whoever can change what the list follows can change the addresses.{' '}
              <HelpLink to="devices#runner-or-salt-ssh">How this works</HelpLink>
            </FormHelperText>
          </div>
        )}
      </Stack>

      {smart ? (
        <SmartFilterFields
          filter={smart}
          disabled={!editable}
          onChange={(filter, valid) => {
            change(setSmart)(filter);
            setSmartValid(valid);
          }}
          statusOf={statusOf}
          onOpen={setFacts}
        />
      ) : (
        <Stack spacing={2}>
          <Stack direction="row" spacing={1} sx={{ alignItems: 'center' }}>
            <Typography variant="h6" sx={{ flexGrow: 1 }}>
              Devices ({list.devices.length})
            </Typography>
            {stored?.saltSsh && !changed && rows.length > 0 && (
              <Button
                component={Link}
                to={runPath(
                  command({
                    client: 'ssh',
                    tgt: rows.map((device) => device.name).join(','),
                    tgtType: 'list',
                  })
                )}
              >
                Run with salt-ssh ({rows.length})…
              </Button>
            )}
            {listEditable && (
              <>
                <Button
                  disabled={Boolean(stored) && changed}
                  title={stored && changed ? 'Save or discard your changes first' : undefined}
                  onClick={() => setFollowing('plugin')}
                >
                  Fill from another system…
                </Button>
                <Button
                  disabled={Boolean(stored) && changed}
                  title={stored && changed ? 'Save or discard your changes first' : undefined}
                  onClick={() => setFollowing('git')}
                >
                  Follow a Git repository…
                </Button>
                <Button onClick={() => setImporting(true)}>Import…</Button>
                <Button variant="outlined" onClick={() => setEditing({})}>
                  Add device
                </Button>
              </>
            )}
          </Stack>
          {source && (
            <SourceStatus
              source={source}
              part={source.plugin ? `from ${source.runner}` : `file ${source.file}`}
              effect={
                source.plugin
                  ? `Agartha runs the plugin ${every(source.minutes)}.`
                  : 'Agartha reads new commits on its own.'
              }
              kept="The list keeps its devices, and can be edited here again."
              editable={editable}
              disabled={changed}
              pending={follow.isPending}
              failure={follow.error}
              onSync={() => follow.mutate({ id: stored.id, source: 'sync' })}
              onStop={() => follow.mutate({ id: stored.id, source: null })}
              onChange={() => setFollowing(source.plugin ? 'plugin' : 'git')}
            />
          )}
          {follow.data?.late && (
            <Alert severity="info">
              The plugin takes long. Reload this page in a few minutes to see the result.
            </Alert>
          )}
          {list.devices.length > 10 && (
            <TextField
              size="small"
              label="Search"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          )}
          {rows.length > 0 && (
            <TableContainer component={Paper}>
              <Table size="small" aria-label="Devices">
                <TableHead>
                  <TableRow>
                    <TableCell>Name</TableCell>
                    <TableCell>Address</TableCell>
                    <TableCell>User</TableCell>
                    <TableCell>Groups</TableCell>
                    <TableCell>SSH key</TableCell>
                    <TableCell>Last playbook</TableCell>
                    {listEditable && <TableCell>Actions</TableCell>}
                  </TableRow>
                </TableHead>
                <TableBody>
                  {rows.slice(current * PER_PAGE, (current + 1) * PER_PAGE).map((device) => (
                    <TableRow key={device.name}>
                      <TableCell>{device.name}</TableCell>
                      <TableCell>
                        {device.address}
                        {device.port ? ` port ${device.port}` : ''}
                      </TableCell>
                      <TableCell>{device.user}</TableCell>
                      <TableCell>
                        {device.groups?.map((item) => (
                          <Chip key={item} size="small" label={item} sx={{ mr: 0.5 }} />
                        ))}
                      </TableCell>
                      <TableCell>{device.host_keys?.length ? 'Trusted' : 'Not yet'}</TableCell>
                      <TableCell>
                        <LastPlaybook
                          status={statusOf.get(device.name)}
                          onOpen={(status) => setFacts(status)}
                        />
                      </TableCell>
                      {listEditable && (
                        <TableCell>
                          <Button size="small" onClick={() => setEditing({ device })}>
                            Edit
                          </Button>
                          <Button
                            size="small"
                            color="error"
                            onClick={() =>
                              changeList({
                                ...list,
                                devices: list.devices.filter((item) => item !== device),
                              })
                            }
                          >
                            Remove
                          </Button>
                        </TableCell>
                      )}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {rows.length > PER_PAGE && (
                <TablePagination
                  component="div"
                  count={rows.length}
                  page={current}
                  rowsPerPage={PER_PAGE}
                  rowsPerPageOptions={[PER_PAGE]}
                  onPageChange={(_, next) => setPage(next)}
                />
              )}
            </TableContainer>
          )}
          {groups.length > 0 && (
            <Stack
              direction="row"
              useFlexGap
              spacing={1}
              sx={{ flexWrap: 'wrap', alignItems: 'center' }}
            >
              <Typography variant="body2">Groups:</Typography>
              {groups.map(({ size, ...item }) => (
                <Chip
                  key={item.name}
                  label={`${item.name} (${size}${Object.keys(item.variables ?? {}).length > 0 ? ', variables' : ''}${item.children?.length ? `, contains ${item.children.join(', ')}` : ''})`}
                  onClick={listEditable ? () => setGroup(item) : undefined}
                />
              ))}
            </Stack>
          )}
          {listEditable && (
            <VariablesField
              label="Variables of all devices"
              value={text}
              onChange={(value) => {
                // The editor also reports the text that it starts with.
                if (value !== text) change(setText)(value);
              }}
            />
          )}
        </Stack>
      )}

      {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
      {editable && (
        <Stack direction="row" spacing={1} sx={{ justifyContent: 'flex-end' }}>
          <Button onClick={() => navigate('/inventories')}>Back</Button>
          <Button
            variant="contained"
            disabled={
              !changed ||
              !name.trim() ||
              !runner.trim() ||
              !maxRunsValid ||
              (smart ? !smartValid : list.devices.length === 0 || Boolean(error)) ||
              save.isPending
            }
            onClick={() => store(list)}
          >
            Save
          </Button>
        </Stack>
      )}

      {stored && !changed && (
        <ConnectionTest
          inventory={stored.id}
          runner={runner}
          devices={list.devices}
          editable={editable && !smart}
          onTrust={(keys) => {
            const trusted = {
              ...list,
              devices: list.devices.map((device) =>
                keys[device.name] ? { ...device, host_keys: keys[device.name] } : device
              ),
            };
            setList(trusted);
            store(trusted);
          }}
        />
      )}
      {stored && changed && (
        <Typography variant="body2">Save your changes to test the connection.</Typography>
      )}
      {stored && !changed && list.devices.length > 0 && (
        <AdHocCommand inventory={stored.id} runner={runner} />
      )}

      {editing && (
        <DeviceDialog
          device={editing.device}
          taken={list.devices.filter((item) => item !== editing.device).map((item) => item.name)}
          groups={groups.map((item) => item.name)}
          onClose={() => setEditing(null)}
          onSave={(device) => {
            changeList({
              ...list,
              devices: editing.device
                ? list.devices.map((item) => (item === editing.device ? device : item))
                : [...list.devices, device],
            });
            setEditing(null);
          }}
        />
      )}
      {group && (
        <GroupDialog
          group={group}
          groups={groups.map((item) => item.name).filter((item) => item !== group.name)}
          onClose={() => setGroup(null)}
          onSave={(next) => {
            changeList(merge(list, { devices: [], groups: [next] }));
            setGroup(null);
          }}
        />
      )}
      {following === 'git' && <SourceDialog {...followed} />}
      {following === 'plugin' && <PluginDialog {...followed} />}
      {facts && <FactsDialog status={facts} onClose={() => setFacts(null)} />}
      {importing && (
        <ImportDevicesDialog
          onClose={() => setImporting(false)}
          onImport={(added) => {
            const merged = merge({ ...list, variables }, added);
            changeList(merged);
            setText(variablesText(merged.variables));
            setImporting(false);
          }}
        />
      )}
    </Stack>
  );
};

const DevicesView: React.FC = () => {
  const { id = '' } = useParams();
  const isNew = id === 'new';
  const { data, error } = useInventory(id, !isNew);
  if (isNew) return <DevicesForm key="new" />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  if (!data) return <CircularProgress color="success" />;
  // Devices from elsewhere replace what the form shows.
  return (
    <DevicesForm
      key={[
        data.id,
        data.source?.url,
        data.source?.file,
        data.source?.commit,
        data.source?.plugin && data.source.checked_at,
      ].join(' ')}
      stored={data}
    />
  );
};

export default DevicesView;
