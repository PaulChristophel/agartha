import React, { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogContent from '@mui/material/DialogContent';

import useFetchAndStoreSaltAuth from 'src/hooks/auth/useFetchAndStoreSaltAuth.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import { useSession, sessionStore } from 'src/api/session.ts';
import {
  getTwoFactor,
  setupTwoFactor,
  disableTwoFactor,
  renewRecoveryCodes,
  type TwoFactorStatus,
} from 'src/api/twoFactor.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import CodeField from 'src/components/twoFactor/CodeField.tsx';
import RecoveryCodes from 'src/components/twoFactor/RecoveryCodes.tsx';
import SetupTwoFactor from 'src/components/twoFactor/SetupTwoFactor.tsx';

/** Asks for the password, then adds Agartha to an authenticator app. */
const SetupDialog: React.FC<{ methods: string[]; onClose: () => void; onDone: () => void }> = ({
  methods,
  onClose,
  onDone,
}) => {
  const username = useSession().authUser?.username ?? '';
  const [password, setPassword] = useState('');
  const [method, setMethod] = useState(methods[0]);
  const begin = useMutation({
    mutationFn: () => setupTwoFactor({ username, password, method }),
  });
  return (
    // A click beside it must not lose the recovery codes.
    <Dialog open fullWidth maxWidth="xs" onClose={begin.data ? undefined : onClose}>
      <DialogTitle>Set up an authenticator app</DialogTitle>
      <DialogContent>
        {begin.data ? (
          <SetupTwoFactor
            setup={begin.data}
            credentials={{ username, password, method }}
            onDone={onDone}
          />
        ) : (
          <Stack
            spacing={2}
            component="form"
            sx={{ pt: 1 }}
            onSubmit={(event: React.SyntheticEvent) => {
              event.preventDefault();
              begin.mutate();
            }}
          >
            <TextField
              autoFocus
              type="password"
              label="Your password"
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
            {methods.length > 1 && (
              <TextField
                select
                label="Sign-in method"
                value={method}
                onChange={(event) => setMethod(event.target.value)}
              >
                {methods.map((name) => (
                  <MenuItem key={name} value={name}>
                    {name}
                  </MenuItem>
                ))}
              </TextField>
            )}
            {begin.error && <Alert severity="error">{errorMessage(begin.error)}</Alert>}
            <Button type="submit" variant="contained" disabled={!password || begin.isPending}>
              Continue
            </Button>
          </Stack>
        )}
      </DialogContent>
    </Dialog>
  );
};

/** Asks for a code, and does something with it. */
const CodeDialog: React.FC<{
  title: string;
  about: string;
  action: string;
  run: (code: string) => Promise<string[] | void>;
  onClose: () => void;
}> = ({ title, about, action, run, onClose }) => {
  const [code, setCode] = useState('');
  const change = useMutation({
    mutationFn: () => run(code),
    onSuccess: (codes) => {
      if (!codes) onClose();
    },
    onError: () => setCode(''),
  });
  return (
    <Dialog open fullWidth maxWidth="xs" onClose={change.data ? undefined : onClose}>
      <DialogTitle>{title}</DialogTitle>
      <DialogContent>
        {change.data ? (
          <RecoveryCodes codes={change.data} onDone={onClose} />
        ) : (
          <Stack
            spacing={2}
            component="form"
            onSubmit={(event: React.SyntheticEvent) => {
              event.preventDefault();
              change.mutate();
            }}
          >
            <Typography variant="body2">{about}</Typography>
            <CodeField recovery value={code} onChange={setCode} />
            {change.error && <Alert severity="error">{errorMessage(change.error)}</Alert>}
            <Button type="submit" variant="contained" disabled={!code.trim() || change.isPending}>
              {action}
            </Button>
          </Stack>
        )}
      </DialogContent>
    </Dialog>
  );
};

const State: React.FC<{ status: TwoFactorStatus }> = ({ status }) => {
  if (!status.enabled) {
    return (
      <Alert severity={status.required ? 'warning' : 'info'}>
        {status.required
          ? 'Off. Your account needs one, so the next sign-in will ask you to set it up.'
          : 'Off. Your password alone signs you in.'}
      </Alert>
    );
  }
  return (
    <Alert severity={status.recovery_codes < 3 ? 'warning' : 'success'}>
      On.{' '}
      {status.recovery_codes === 1
        ? '1 recovery code is left.'
        : `${status.recovery_codes} recovery codes are left.`}
      {status.recovery_codes < 3 && ' Make new ones before you run out.'}
    </Alert>
  );
};

/** Lets users ask for a code from their phone besides their password. */
const TwoFactor: React.FC = () => {
  const queryClient = useQueryClient();
  const { postSaltAuth } = useFetchAndStoreSaltAuth();
  const [open, setOpen] = useState<'setup' | 'codes' | 'off' | null>(null);
  const { data: status, error } = useQuery({
    queryKey: queryKeys.auth.twoFactor(),
    queryFn: ({ signal }) => getTwoFactor(signal),
  });
  const refresh = () => queryClient.invalidateQueries({ queryKey: queryKeys.auth.twoFactor() });
  // The new session has no Salt token yet. Without one, the next command gets it.
  const renewSalt = () => postSaltAuth().catch(() => undefined);

  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  // Single sign-on has its own second factor.
  if (!status || (status.methods.length === 0 && !status.enabled)) return null;
  return (
    <Stack spacing={2}>
      <Typography variant="h6">Two-factor sign-in</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Signing in with your password then also needs a code from an authenticator app on your
        phone, so a stolen password isn’t enough. Turning it on or off signs you out everywhere
        else. API tokens and schedules go on without it.{' '}
        <HelpLink to="getting-started#two-factor-sign-in">How it works</HelpLink>
      </Typography>
      <State status={status} />
      {!status.enabled && !status.available && (
        <Typography variant="body2">
          It can’t be set up yet, because credentials.key isn’t set in the configuration of Agartha.
        </Typography>
      )}
      <Stack direction="row" spacing={1}>
        {!status.enabled && status.available && (
          <Button variant="outlined" onClick={() => setOpen('setup')}>
            Set up
          </Button>
        )}
        {status.enabled && (
          <>
            <Button variant="outlined" onClick={() => setOpen('codes')}>
              New recovery codes
            </Button>
            <Button color="error" onClick={() => setOpen('off')}>
              {status.required ? 'Change app' : 'Turn off'}
            </Button>
          </>
        )}
      </Stack>
      {open === 'setup' && (
        <SetupDialog
          methods={status.methods}
          onClose={() => setOpen(null)}
          onDone={() => {
            setOpen(null);
            void renewSalt();
            void refresh();
          }}
        />
      )}
      {open === 'codes' && (
        <CodeDialog
          title="New recovery codes"
          about="The old ones stop working."
          action="Make new codes"
          run={renewRecoveryCodes}
          onClose={() => {
            setOpen(null);
            void refresh();
          }}
        />
      )}
      {open === 'off' && (
        <CodeDialog
          title={status.required ? 'Change the authenticator app' : 'Turn off two-factor sign-in'}
          about={
            status.required
              ? 'Your account needs a second factor. This removes the old app and signs you out; the next sign-in sets up the new one.'
              : 'Your password alone will sign you in again.'
          }
          action={status.required ? 'Remove the old app' : 'Turn off'}
          run={async (code) => {
            if (await disableTwoFactor(code)) void renewSalt();
            else sessionStore.clear();
          }}
          onClose={() => {
            setOpen(null);
            void refresh();
          }}
        />
      )}
    </Stack>
  );
};

export default TwoFactor;
