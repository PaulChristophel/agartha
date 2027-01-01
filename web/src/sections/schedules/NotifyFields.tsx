import React from 'react';

import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import {
  useChannels,
  type Channel,
  useTestChannel,
  type Notifications,
} from 'src/hooks/schedules/useSchedules.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

const NOTIFY: [Notifications['notify'], string][] = [
  ['never', 'Nobody'],
  ['failure', 'If it fails or doesn’t run'],
  ['always', 'After every run'],
];

interface NotifyFieldsProps {
  value: Notifications;
  onChange: (value: Notifications) => void;
  /** What the channel for the user's own email address is called. */
  ownEmail?: string;
  /** Tells which runs this is about. */
  help?: string;
}

/** Chooses when to send notifications, and where. */
const NotifyFields: React.FC<NotifyFieldsProps> = ({
  value,
  onChange,
  ownEmail = 'My email address',
  help,
}) => {
  const { notify, channels: chosen } = value;
  const { data: channels = [] } = useChannels();
  const test = useTestChannel();
  // Channels that the administrator removed still show, so that they can be taken out.
  const names = [...new Set([...channels.map(({ name }) => name), ...chosen])];
  const labelOf = ({ name, type }: Channel) => (name === '@me' ? ownEmail : `${name} (${type})`);
  const channelLabel = (name: string) => {
    const channel = channels.find((item) => item.name === name);
    if (channel) return labelOf(channel);
    return `${name === '@me' ? ownEmail : name} (no longer available)`;
  };
  return (
    <>
      <TextField
        select
        label="Notify"
        value={notify}
        helperText={help}
        onChange={(event) =>
          onChange({ ...value, notify: event.target.value as Notifications['notify'] })
        }
      >
        {NOTIFY.map(([option, label]) => (
          <MenuItem key={option} value={option}>
            {label}
          </MenuItem>
        ))}
      </TextField>
      {notify !== 'never' && names.length === 0 && (
        <Alert severity="info">
          No way to send notifications is set up. An administrator can add email, Teams, Slack and
          other webhooks in the configuration of Agartha.
        </Alert>
      )}
      {notify !== 'never' && names.length > 0 && (
        <TextField
          select
          label="Send to"
          value={chosen}
          error={chosen.length === 0}
          helperText="Messages name the job, the result and the minions, but no output."
          onChange={(event) =>
            onChange({ ...value, channels: event.target.value as unknown as string[] })
          }
          slotProps={{ select: { multiple: true } }}
        >
          {names.map((name) => (
            <MenuItem key={name} value={name}>
              {channelLabel(name)}
            </MenuItem>
          ))}
        </TextField>
      )}
      {notify !== 'never' &&
        chosen.map((name) => (
          <Button
            key={name}
            size="small"
            disabled={test.isPending}
            onClick={() => test.mutate(name)}
            sx={{ alignSelf: 'flex-start' }}
          >
            Send a test to {channelLabel(name)}
          </Button>
        ))}
      {test.data && <Alert severity="success">A test was sent to {channelLabel(test.data)}.</Alert>}
      {test.error && <Alert severity="error">{errorMessage(test.error)}</Alert>}
    </>
  );
};

export default NotifyFields;
