import React, { useState } from 'react';
import { useMutation } from '@tanstack/react-query';

import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Autocomplete from '@mui/material/Autocomplete';
import FormControlLabel from '@mui/material/FormControlLabel';

import { startAdHoc } from 'src/hooks/runs/useRuns.ts';
import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';

import HelpLink from 'src/components/HelpLink.tsx';

import RunOutcome from '../playbooks/RunOutcome.tsx';
import { environmentValid } from './environments.ts';
import { MODULES, limitValid, moduleValid } from './adHoc.ts';
import CredentialPicker from '../credentials/CredentialPicker.tsx';

/** Runs one Ansible module on the devices, like the ansible command. */
const AdHocCommand: React.FC<{ inventory: number; runner: string }> = ({ inventory, runner }) => {
  const { data: enabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, enabled);
  const [module, setModule] = useState('ansible.builtin.shell');
  const [args, setArgs] = useState('');
  const [limit, setLimit] = useState('');
  const [environment, setEnvironment] = useState('');
  const [become, setBecome] = useState(false);
  const [check, setCheck] = useState(false);
  const [chosen, setChosen] = useState<number[]>([]);
  const run = useMutation({
    mutationFn: () =>
      startAdHoc({
        inventory_id: inventory,
        module: module.trim(),
        args,
        limit: limit.trim(),
        environment,
        become,
        check,
        credentials: chosen,
      }),
  });
  const valid = moduleValid(module) && limitValid(limit) && environmentValid(environment);

  return (
    <Stack spacing={2}>
      <Typography variant="h6">Run a command</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Runs one Ansible module on the devices from {runner}, as the ansible command does, without a
        playbook. Only devices whose SSH key is trusted are reached.{' '}
        <HelpLink to="devices#run-a-command-on-them">How this works</HelpLink>
      </Typography>
      <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
        <Autocomplete
          freeSolo
          options={MODULES}
          value={module}
          onInputChange={(_event, value) => setModule(value)}
          sx={{ minWidth: 260 }}
          renderInput={(params) => (
            <TextField {...params} label="Module" error={!moduleValid(module)} />
          )}
        />
        <TextField
          fullWidth
          label="Arguments"
          placeholder="uptime, or name=htop state=present"
          value={args}
          onChange={(event) => setArgs(event.target.value)}
          slotProps={{ htmlInput: { spellCheck: false, style: { fontFamily: 'monospace' } } }}
        />
        <TextField
          label="Limit"
          placeholder="All devices"
          value={limit}
          error={!limitValid(limit)}
          onChange={(event) => setLimit(event.target.value)}
          helperText="Names or groups"
        />
        <TextField
          label="Ansible environment"
          value={environment}
          error={!environmentValid(environment)}
          placeholder="Default"
          onChange={(event) => setEnvironment(event.target.value.trim())}
          helperText="Such as 2.16"
          slotProps={{ inputLabel: { shrink: true } }}
        />
      </Stack>
      <Stack direction="row" spacing={2}>
        <FormControlLabel
          control={<Checkbox checked={become} onChange={(_e, value) => setBecome(value)} />}
          label="As root (become)"
        />
        <FormControlLabel
          control={<Checkbox checked={check} onChange={(_e, value) => setCheck(value)} />}
          label="Check only, change nothing"
        />
      </Stack>
      {enabled && (
        <CredentialPicker credentials={credentials} value={chosen} onChange={setChosen} />
      )}
      <Button
        variant="contained"
        disabled={!valid || run.isPending}
        onClick={() => run.mutate()}
        sx={{ alignSelf: 'flex-start' }}
      >
        Run
      </Button>
      <RunOutcome isPending={run.isPending} error={run.error} run={run.data} />
    </Stack>
  );
};

export default AdHocCommand;
