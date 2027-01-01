import React, { useState } from 'react';
import { useQuery, useMutation } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';
import TableContainer from '@mui/material/TableContainer';

import { testDevices } from 'src/hooks/runs/useRuns.ts';
import type { Device } from 'src/hooks/inventories/useInventories.ts';
import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';

import RunnerCheck from './RunnerCheck.tsx';
import InstallEnvironment from './InstallEnvironment.tsx';
import CapableMinions from '../playbooks/CapableMinions.tsx';
import CredentialPicker from '../credentials/CredentialPicker.tsx';
import { keyState, readTest, fingerprint, type KeyState } from './deviceList.ts';

const KEYS: Record<KeyState, string> = {
  none: 'It showed no SSH key.',
  new: 'New: nobody has trusted its key yet.',
  trusted: 'Trusted',
  changed: 'Changed! It shows another key than the trusted one.',
};

/** Shows the fingerprints of keys, to compare them with those on the device. */
const Fingerprints: React.FC<{ keys: string[] }> = ({ keys }) => {
  const { data = [] } = useQuery({
    queryKey: ['fingerprints', keys],
    queryFn: () => Promise.all(keys.map(fingerprint)),
    staleTime: Infinity,
    retry: false,
  });
  return data.map((text) => (
    <Typography key={text} variant="caption" component="div" sx={{ overflowWrap: 'anywhere' }}>
      {text}
    </Typography>
  ));
};

interface ConnectionTestProps {
  inventory: number;
  runner: string;
  devices: Device[];
  /** Whether the user may trust keys, which changes the inventory. */
  editable: boolean;
  onTrust: (keys: Record<string, string[]>) => void;
}

/** Finds out whether the runner reaches the stored devices, and lets the user trust their keys. */
const ConnectionTest: React.FC<ConnectionTestProps> = ({
  inventory,
  runner,
  devices,
  editable,
  onTrust,
}) => {
  const { data: enabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, enabled);
  const [chosen, setChosen] = useState<number[]>([]);
  const test = useMutation({
    mutationFn: async () => readTest(await testDevices(inventory, chosen)),
  });
  const rows = devices.map((device) => {
    const shown = test.data?.keys[device.name] ?? [];
    return {
      name: device.name,
      shown,
      state: keyState(device.host_keys, shown),
      login: test.data?.logins[device.name],
    };
  });
  const fresh = rows.filter(({ state }) => state === 'new');
  const trust = (items: typeof rows) =>
    onTrust(Object.fromEntries(items.map(({ name, shown }) => [name, shown])));

  return (
    <Stack spacing={2}>
      <Typography variant="h6">Connection</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Signs in to every device from {runner} and changes nothing. Ansible only connects to devices
        whose SSH key is trusted, so test first, trust the keys, and then test again.{' '}
        <HelpLink to="devices#if-a-device-doesnt-work">If a device doesn’t work</HelpLink>
      </Typography>
      <RunnerCheck key={runner} runner={runner} />
      <CapableMinions tgt={runner} tgtType="list" />
      <InstallEnvironment key={`environment ${runner}`} runner={runner} />
      {enabled && (
        <CredentialPicker credentials={credentials} value={chosen} onChange={setChosen} />
      )}
      <Button
        variant="outlined"
        disabled={test.isPending}
        onClick={() => test.mutate()}
        sx={{ alignSelf: 'flex-start' }}
      >
        Test connection
      </Button>
      {test.isPending && <LinearProgress aria-label="Testing the connection" />}
      {test.error && <Alert severity="error">{errorMessage(test.error)}</Alert>}
      {test.data && (
        <>
          {editable && fresh.length > 0 && (
            <Alert
              severity="info"
              action={
                <Button size="small" onClick={() => trust(fresh)}>
                  Trust {fresh.length === 1 ? 'this key' : `these ${fresh.length} keys`}
                </Button>
              }
            >
              {fresh.length === 1 ? 'One device has' : `${fresh.length} devices have`} a key that
              isn’t trusted yet. On a network that you don’t trust, compare the fingerprints with
              those on the devices first.
            </Alert>
          )}
          <TableContainer>
            <Table size="small" aria-label="Results of the test">
              <TableHead>
                <TableRow>
                  <TableCell>Device</TableCell>
                  <TableCell>SSH key</TableCell>
                  <TableCell>Sign-in</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {rows.map(({ name, shown, state, login }) => (
                  <TableRow key={name}>
                    <TableCell>{name}</TableCell>
                    <TableCell>
                      <Typography
                        variant="body2"
                        color={state === 'changed' ? 'error' : 'textPrimary'}
                      >
                        {KEYS[state]}
                      </Typography>
                      {(state === 'new' || state === 'changed') && <Fingerprints keys={shown} />}
                      {editable && state === 'changed' && (
                        <Button
                          size="small"
                          color="error"
                          onClick={() => trust(rows.filter((row) => row.name === name))}
                        >
                          Trust the new key
                        </Button>
                      )}
                    </TableCell>
                    <TableCell sx={{ overflowWrap: 'anywhere' }}>
                      {!login && 'Not tested'}
                      {login?.ok && 'Works'}
                      {login &&
                        !login.ok &&
                        (state === 'new' || state === 'changed'
                          ? 'Trust the key first.'
                          : login.message)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
        </>
      )}
    </Stack>
  );
};

export default ConnectionTest;
