import React from 'react';

import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';
import {
  reportValid,
  type GitReport,
  type GitServer,
  useCheckReport,
} from 'src/hooks/schedules/useSchedules.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

const SERVERS: [GitServer, string][] = [
  ['github', 'GitHub'],
  ['gitlab', 'GitLab'],
  ['gitea', 'Gitea or Forgejo'],
];

const noReport: GitReport = { server: 'github', url: '', credential_id: 0, label: '' };

/** Most GitLab servers say so in their names. */
const guessServer = (url: string, current: GitServer): GitServer => {
  const host = /^https:\/\/([^/]+)/.exec(url)?.[1] ?? '';
  if (host.includes('github')) return 'github';
  if (host.includes('gitlab')) return 'gitlab';
  if (/gitea|forgejo|codeberg/.test(host)) return 'gitea';
  return current;
};

interface ReportFieldsProps {
  value: GitReport | null;
  onChange: (value: GitReport | null) => void;
  jobName?: string;
}

/** Chooses whether commits of a webhook get marked with the results, and where. */
const ReportFields: React.FC<ReportFieldsProps> = ({ value, onChange, jobName = 'job' }) => {
  const { data: enabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, enabled);
  const check = useCheckReport();
  const tokens = credentials.filter(({ kind }) => kind === 'git_token');
  const change = (part: Partial<GitReport>) => {
    check.reset();
    if (value) onChange({ ...value, ...part });
  };
  return (
    <>
      <FormControlLabel
        control={
          <Switch
            checked={value !== null}
            onChange={(event) => onChange(event.target.checked ? noReport : null)}
          />
        }
        label="Report the result to Git"
      />
      {value && !enabled && (
        <Alert severity="info">
          This needs an access token, and the credential store is off. An administrator can turn it
          on in the configuration of Agartha.
        </Alert>
      )}
      {value && enabled && (
        <>
          <TextField
            required
            label="Repository"
            placeholder="https://github.com/owner/repository"
            helperText="Only commits of this repository get marked, as pending, passed or failed."
            value={value.url}
            onChange={({ target: { value: url } }) =>
              change({ url, server: guessServer(url, value.server) })
            }
            slotProps={{ inputLabel: { shrink: true } }}
          />
          <TextField
            select
            label="Git server"
            value={value.server}
            onChange={(event) => change({ server: event.target.value as GitServer })}
          >
            {SERVERS.map(([server, label]) => (
              <MenuItem key={server} value={server}>
                {label}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            required
            label="Access token"
            helperText="It must be allowed to write commit statuses. Add it on the Credentials page as a Git access token."
            value={value.credential_id || ''}
            onChange={(event) => change({ credential_id: Number(event.target.value) })}
          >
            {tokens.map(({ id, name }) => (
              <MenuItem key={id} value={id}>
                {name}
              </MenuItem>
            ))}
            {value.credential_id > 0 && !tokens.some(({ id }) => id === value.credential_id) && (
              <MenuItem value={value.credential_id}>A credential that is gone</MenuItem>
            )}
          </TextField>
          <TextField
            label="Label (optional)"
            placeholder={`agartha/${jobName}`}
            helperText="Everyone who can see the repository sees the label, the result, how many minions it concerns, and a link to Agartha."
            value={value.label}
            onChange={(event) => change({ label: event.target.value })}
            slotProps={{ inputLabel: { shrink: true }, htmlInput: { maxLength: 100 } }}
          />
          <Button
            size="small"
            disabled={!reportValid(value) || check.isPending}
            onClick={() => check.mutate(value)}
            sx={{ alignSelf: 'flex-start' }}
          >
            Check access
          </Button>
          {check.isSuccess && (
            <Alert severity="success">
              The token can read the repository. Whether it may also write commit statuses shows at
              the first report.
            </Alert>
          )}
          {check.error && <Alert severity="error">{errorMessage(check.error)}</Alert>}
        </>
      )}
    </>
  );
};

export default ReportFields;
