import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import IconButton from '@mui/material/IconButton';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DeleteIcon from '@mui/icons-material/Delete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import {
  useSettings,
  type Setting,
  useResetSetting,
  useChangeSetting,
  type ChannelInput,
} from 'src/hooks/admin/useAdmin.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

const SWITCHES = ['alerts.conformity', 'alerts.failures', 'alerts.new_keys'];

const NUMBERS = [
  'alerts.quiet_days',
  'api_tokens.max_days',
  'api_tokens.default_days',
  'auth.max_failed_sign_ins',
  'cleanup.events_days',
  'cleanup.jobs_days',
  'conformity.refresh_hours',
];

const HELP: Record<string, string> = {
  'alerts.channel':
    'The notification channel that gets alerts about minions. Leave it empty for no alerts.',
  'alerts.quiet_days':
    'Alert about accepted minions that returned nothing for this many days, up to 90. 0 turns it off.',
  'alerts.conformity': 'Alert about minions that no longer conform with their highstate.',
  'alerts.failures':
    'Tell the channel in alerts.channel about functions that fail at least 10 times in a day and far more often than in the two weeks before.',
  'alerts.new_keys':
    'Alert about keys that wait to be accepted. This needs Salt to keep its keys in the database.',
  'api_tokens.max_days':
    'The longest that an API token lasts, in days. Lowering it also ends older tokens. 0 allows tokens that never expire.',
  'api_tokens.default_days':
    'The lifetime that the page suggests for new tokens, in days. 0 suggests no end, if the maximum allows it.',
  'auth.max_failed_sign_ins':
    'How many wrong passwords are allowed before Agartha makes people wait. 0 turns the limit off.',
  'auth.require_two_factor':
    'Who needs a code from an authenticator app besides the password of a local or LDAP account. Whoever needs one and has none sets it up at the next sign-in. Everyone else can turn it on in their preferences. CAS and OpenID Connect aren’t affected.',
  'cleanup.events_days':
    'Delete events of the Salt master after this many days, from 7 to 3650. 0 deletes none.',
  'cleanup.jobs_days':
    'Delete jobs and their returns after this many days, from 7 to 3650. 0 deletes none. It must be more than alerts.quiet_days. The latest highstate of each minion always stays.',
  'conformity.refresh_hours':
    'How old the conformity data may get before Agartha collects it again, in hours, up to 168. 0 leaves it to the button on the Conformity page.',
  'notifications.url': 'Agartha’s own address, for links in notifications.',
  'notifications.email.server': 'The mail server, with its port, such as smtp.example.org:587.',
  'notifications.email.from': 'The address that notifications come from.',
  'notifications.email.security': 'How the connection to the mail server is protected.',
  'notifications.email.username': 'The user to sign in to the mail server as, if it needs one.',
  'notifications.email.password':
    'The password of the mail server. It isn’t shown again; reset the setting to remove it.',
  'playbooks.galaxy_server':
    'Your own Ansible Galaxy server, such as https://mirror.example.com/api/galaxy/. The roles and collections in the requirements.yml of projects then come from there instead of the public Galaxy. Requirements that name a Git repository or another address aren’t affected. Leave it empty to follow the configuration of Ansible on each machine.',
  'playbooks.pip_index':
    'Your own Python package index, such as https://mirror.example.com/pypi/simple. Installing Ansible on minions and runners then uses it instead of PyPI. Leave it empty to follow the configuration of pip on each machine.',
  'notifications.channels':
    'Where people can send notifications of scheduled jobs, and where alerts can go. Addresses of webhooks stay secret: leave one empty to keep it.',
};

const CHANNEL_TYPES: ChannelInput['type'][] = ['teams', 'slack', 'webhook', 'email'];

const ChannelsEditor: React.FC<{
  channels: ChannelInput[];
  known: Set<string>;
  onChange: (channels: ChannelInput[]) => void;
}> = ({ channels, known, onChange }) => {
  const update = (index: number, change: Partial<ChannelInput>) =>
    onChange(channels.map((channel, i) => (i === index ? { ...channel, ...change } : channel)));
  return (
    <Stack spacing={2}>
      {channels.map((channel, index) => (
        // The rows have no identity of their own while names are typed.

        <Stack key={index} direction="row" spacing={1} sx={{ alignItems: 'flex-start' }}>
          <TextField
            size="small"
            label="Name"
            value={channel.name}
            onChange={(event) => update(index, { name: event.target.value })}
            sx={{ width: 160 }}
          />
          <TextField
            select
            size="small"
            label="Type"
            value={channel.type}
            onChange={(event) =>
              update(index, { type: event.target.value as ChannelInput['type'] })
            }
            sx={{ width: 120 }}
          >
            {CHANNEL_TYPES.map((type) => (
              <MenuItem key={type} value={type}>
                {type}
              </MenuItem>
            ))}
          </TextField>
          {channel.type === 'email' ? (
            <TextField
              size="small"
              label="Send to"
              helperText="Email addresses, separated by commas"
              value={channel.to.join(', ')}
              onChange={(event) =>
                update(index, {
                  to: event.target.value
                    .split(',')
                    .map((address) => address.trim())
                    .filter(Boolean),
                })
              }
              sx={{ flex: 1 }}
            />
          ) : (
            <TextField
              size="small"
              type="password"
              autoComplete="off"
              label="Address"
              placeholder={
                known.has(`${channel.name}\u0000${channel.type}`) ? 'Unchanged' : 'https://…'
              }
              slotProps={{ inputLabel: { shrink: true } }}
              value={channel.url}
              onChange={(event) => update(index, { url: event.target.value })}
              sx={{ flex: 1 }}
            />
          )}
          <IconButton
            aria-label={`Remove ${channel.name || 'channel'}`}
            onClick={() => onChange(channels.filter((_, i) => i !== index))}
          >
            <DeleteIcon />
          </IconButton>
        </Stack>
      ))}
      <Button
        sx={{ alignSelf: 'flex-start' }}
        onClick={() => onChange([...channels, { name: '', type: 'teams', url: '', to: [] }])}
      >
        Add channel
      </Button>
    </Stack>
  );
};

const initialText = (setting: Setting) => (setting.secret ? '' : setting.value);

/** Changes an editable setting, or resets it to its default. */
const SettingDialog: React.FC<{ setting: Setting; onClose: () => void }> = ({
  setting,
  onClose,
}) => {
  const change = useChangeSetting();
  const reset = useResetSetting();
  const [text, setText] = useState(initialText(setting));
  const shown = setting.channels ?? [];
  const [channels, setChannels] = useState<ChannelInput[]>(
    shown.map(({ name, type, to }) => ({ name, type, to, url: '' }))
  );
  const known = new Set(
    shown.filter((channel) => channel.has_url).map(({ name, type }) => `${name}\u0000${type}`)
  );
  const isChannels = setting.key === 'notifications.channels';
  const isNumber = NUMBERS.includes(setting.key);
  const { data: settings = [] } = useSettings();
  const channelNames = settings
    .find(({ key }) => key === 'notifications.channels')
    ?.channels?.map(({ name }) => name);
  const busy = change.isPending || reset.isPending;
  const error = change.error ?? reset.error;

  const save = () => {
    let value: unknown = text;
    if (isChannels) value = channels;
    else if (isNumber) value = Number(text);
    else if (SWITCHES.includes(setting.key)) value = text === 'true';
    change.mutate({ key: setting.key, value }, { onSuccess: onClose });
  };

  let field: React.ReactNode;
  if (isChannels) {
    field = <ChannelsEditor channels={channels} known={known} onChange={setChannels} />;
  } else if (SWITCHES.includes(setting.key)) {
    field = (
      <TextField select label="Value" value={text} onChange={(e) => setText(e.target.value)}>
        <MenuItem value="true">On</MenuItem>
        <MenuItem value="false">Off</MenuItem>
      </TextField>
    );
  } else if (setting.key === 'alerts.channel') {
    // A channel that is gone stays in the list, so that the field can show it.
    const names = [...new Set([...(channelNames ?? []), ...(text ? [text] : [])])];
    field = (
      <TextField
        select
        label="Channel"
        value={text}
        onChange={(e) => setText(e.target.value)}
        helperText={names.length === 0 ? 'Add one to notifications.channels first.' : undefined}
        slotProps={{ inputLabel: { shrink: true }, select: { displayEmpty: true } }}
      >
        <MenuItem value="">None (no alerts)</MenuItem>
        {names.map((name) => (
          <MenuItem key={name} value={name}>
            {name}
          </MenuItem>
        ))}
      </TextField>
    );
  } else if (setting.key === 'auth.require_two_factor') {
    field = (
      <TextField select label="Who" value={text} onChange={(e) => setText(e.target.value)}>
        <MenuItem value="off">Nobody has to</MenuItem>
        <MenuItem value="superusers">Superusers and staff</MenuItem>
        <MenuItem value="all">Everyone except service accounts</MenuItem>
      </TextField>
    );
  } else if (setting.key === 'notifications.email.security') {
    field = (
      <TextField select label="Security" value={text} onChange={(e) => setText(e.target.value)}>
        <MenuItem value="starttls">STARTTLS</MenuItem>
        <MenuItem value="tls">TLS</MenuItem>
        <MenuItem value="none">None (only without a username)</MenuItem>
      </TextField>
    );
  } else {
    field = (
      <TextField
        autoFocus
        label="Value"
        type={setting.secret ? 'password' : isNumber ? 'number' : 'text'}
        autoComplete="off"
        placeholder={setting.secret && setting.set ? 'Unchanged' : undefined}
        slotProps={{ inputLabel: { shrink: true }, htmlInput: isNumber ? { min: 0 } : undefined }}
        value={text}
        onChange={(event) => setText(event.target.value)}
      />
    );
  }

  return (
    <Dialog open onClose={busy ? undefined : onClose} fullWidth maxWidth={isChannels ? 'md' : 'sm'}>
      <DialogTitle sx={{ fontFamily: 'monospace' }}>{setting.key}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          {HELP[setting.key] && (
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              {HELP[setting.key]}
            </Typography>
          )}
          {setting.ignored && (
            <Alert severity="warning">The stored value isn’t used: {setting.ignored}.</Alert>
          )}
          {field}
          {setting.key === 'auth.require_two_factor' && text === 'all' && (
            <Alert severity="warning">
              Scripts and services that sign in with a password can’t any more, unless you marked
              their accounts as service accounts under Users first.
            </Alert>
          )}
          {setting.key.startsWith('cleanup.') && Number(text) > 0 && (
            <Alert severity="warning">
              Everything older is deleted within minutes, for everyone, and can’t be restored.
            </Alert>
          )}
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            Takes effect at once. If the configuration file or {setting.env} sets it later, that
            wins.
          </Typography>
          {error && <Alert severity="error">{errorMessage(error)}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        {setting.stored && (
          <Button
            color="error"
            disabled={busy}
            onClick={() => reset.mutate(setting.key, { onSuccess: onClose })}
            sx={{ mr: 'auto' }}
          >
            Reset to default
          </Button>
        )}
        <Button onClick={onClose} disabled={busy}>
          Cancel
        </Button>
        <Button
          variant="contained"
          onClick={save}
          disabled={busy || (!isChannels && setting.secret && text === '')}
        >
          Save
        </Button>
      </DialogActions>
    </Dialog>
  );
};

export default SettingDialog;
