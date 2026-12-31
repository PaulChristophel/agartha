import { useSearchParams } from 'react-router-dom';
import { useRef, useState, useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';
import Card from '@mui/material/Card';
import Stack from '@mui/material/Stack';
import Select from '@mui/material/Select';
import Button from '@mui/material/Button';
import Divider from '@mui/material/Divider';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import IconButton from '@mui/material/IconButton';
import { alpha, useTheme } from '@mui/material/styles';
import Visibility from '@mui/icons-material/Visibility';
import InputAdornment from '@mui/material/InputAdornment';
import VisibilityOff from '@mui/icons-material/VisibilityOff';

import { useRouter } from 'src/routes/hooks';

import useFetchAndStoreSaltAuth from 'src/hooks/auth/useFetchAndStoreSaltAuth.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { bgGradient } from 'src/theme/css';
import { isApiError } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { sessionStore } from 'src/api/session.ts';
import { Version, GetStartedURL, ForgotPasswordURL } from 'src/config.ts';
import { login, getSession, getAuthMethods, type LoginRequest } from 'src/api/auth.ts';
import { missingFactor, setupTwoFactor, type TwoFactorSetup } from 'src/api/twoFactor.ts';

import Logo from 'src/components/logo';
import CodeField from 'src/components/twoFactor/CodeField.tsx';
import SetupTwoFactor from 'src/components/twoFactor/SetupTwoFactor.tsx';

import { takePage } from './returnPath.ts';

const SSO_ERRORS: Record<string, string> = {
  expired: 'This sign-in took too long or was started elsewhere. Try again.',
  denied: 'The sign-in service refused to sign you in.',
  unavailable: 'The sign-in service can’t be reached. Try again later.',
  tokens_only: 'This account can only use API tokens.',
  inactive: 'Your Agartha account is not active.',
  local_account: 'Your username belongs to a local account. Sign in with its password instead.',
};

const LoginView: React.FC = () => {
  const theme = useTheme();
  const router = useRouter();
  const queryClient = useQueryClient();
  const [showPassword, setShowPassword] = useState(false);
  const [selectedAuthMethod, setSelectedAuthMethod] = useState('');
  const [loginError, setLoginError] = useState('');
  // What was typed, once the password turned out right but something is missing.
  const [proven, setProven] = useState<LoginRequest | null>(null);
  const [setup, setSetup] = useState<TwoFactorSetup | null>(null);
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const { postSaltAuth } = useFetchAndStoreSaltAuth();
  const { data: methods } = useQuery({
    queryKey: queryKeys.auth.methods(),
    queryFn: ({ signal }) => getAuthMethods(signal),
  });
  const enabled = methods?.auth_methods ?? [];
  // The others don't take a password here.
  const authMethods = ['ldap', 'local'].filter((method) => enabled.includes(method));
  const services = [
    { method: 'cas', name: 'CAS' },
    { method: 'oidc', name: methods?.oidc_name || 'single sign-on' },
  ].filter(({ method }) => enabled.includes(method));
  const [params] = useSearchParams();
  const returned = params.get('sso') === 'done';
  const ssoError = params.get('sso_error');
  const started = useRef(false);

  const effectiveAuthMethod = selectedAuthMethod || authMethods[0] || '';

  // Expects the session cookie to be there already.
  const openSession = async () => {
    const authUser = await queryClient.fetchQuery({
      queryKey: queryKeys.auth.session(),
      queryFn: ({ signal }) => getSession(signal),
      staleTime: 0,
    });
    // Someone else may have been signed in before.
    queryClient.removeQueries({ queryKey: queryKeys.preferences.all() });
    sessionStore.setAuthenticated(authUser);
    await postSaltAuth();
    // Salt has just told what this user can read.
    queryClient.removeQueries({ queryKey: queryKeys.saltAccess.all() });

    // Back to the page that asked to sign in, or else to the home page.
    router.push(takePage());
  };

  useEffect(() => {
    if (!returned || started.current) return;
    started.current = true;
    openSession().catch((err) => {
      console.error('Single sign-on error:', err);
      setLoginError(
        'You were recognized, but Salt did not let you in. You may not have access yet.'
      );
    });
  });

  const startOver = () => {
    setProven(null);
    setSetup(null);
    setCode('');
  };

  const signIn = async (credentials: LoginRequest) => {
    setLoginError('');
    setBusy(true);
    try {
      await login(credentials);
      await openSession();
    } catch (err) {
      const missing = missingFactor(err);
      if (missing === 'setup') {
        try {
          setSetup(await setupTwoFactor(credentials));
          setProven(credentials);
        } catch (setupError) {
          setLoginError(errorMessage(setupError));
        }
        return;
      }
      if (missing === 'code') {
        // Asking for the code the first time is no error.
        if (credentials.code) setLoginError(errorMessage(err));
        setProven({ ...credentials, code: undefined });
        setCode('');
        return;
      }
      console.error('Login error:', err);
      setLoginError(
        isApiError(err) && (err.status === 429 || credentials.code)
          ? errorMessage(err)
          : 'Unable to sign in. Check your credentials and try again.'
      );
    } finally {
      setBusy(false);
    }
  };

  const handleSubmit = async (event: React.SyntheticEvent) => {
    event.preventDefault();
    const username = (document.querySelector('input[name="username"]') as HTMLInputElement).value;
    const password = (document.querySelector('input[name="password"]') as HTMLInputElement).value;
    await signIn({ username, password, method: effectiveAuthMethod });
  };

  const message =
    loginError ||
    (ssoError && (SSO_ERRORS[ssoError] ?? 'Unable to sign in. Try again or ask an administrator.'));

  const renderForm = (
    <form onSubmit={handleSubmit}>
      <Stack spacing={3}>
        <TextField name="username" label="Username" />

        <TextField
          name="password"
          label="Password"
          type={showPassword ? 'text' : 'password'}
          slotProps={{
            input: {
              endAdornment: (
                <InputAdornment position="end">
                  <IconButton
                    aria-label={showPassword ? 'Hide password' : 'Show password'}
                    onClick={() => setShowPassword(!showPassword)}
                    edge="end"
                  >
                    {showPassword ? (
                      <Visibility fontSize="small" />
                    ) : (
                      <VisibilityOff fontSize="small" />
                    )}
                  </IconButton>
                </InputAdornment>
              ),
            },
          }}
        />

        <Select
          value={effectiveAuthMethod}
          onChange={(e) => setSelectedAuthMethod(e.target.value)}
          displayEmpty
          slotProps={{ input: { 'aria-label': 'Select Auth Method' } }}
        >
          {authMethods.map((method) => (
            <MenuItem key={method} value={method}>
              {method}
            </MenuItem>
          ))}
        </Select>
      </Stack>

      <Stack
        direction="row"
        sx={{
          alignItems: 'center',
          justifyContent: 'flex-end',
          my: 3,
        }}
      >
        <Link variant="subtitle2" underline="hover" href={ForgotPasswordURL}>
          Forgot password?
        </Link>
      </Stack>

      <Button fullWidth size="large" type="submit" variant="contained" color="inherit">
        Login
      </Button>
    </form>
  );

  const renderSecondFactor = proven && (
    <Stack spacing={2} sx={{ mt: 3 }}>
      {setup ? (
        <>
          <Typography variant="body2">
            Your account needs a second factor besides the password.
          </Typography>
          <SetupTwoFactor
            setup={setup}
            credentials={proven}
            onDone={() => {
              openSession().catch((err) => {
                console.error('Login error:', err);
                startOver();
                setLoginError('Two-factor sign-in is on, but signing in failed. Try again.');
              });
            }}
          />
        </>
      ) : (
        <Stack
          spacing={2}
          component="form"
          onSubmit={(event: React.SyntheticEvent) => {
            event.preventDefault();
            void signIn({ ...proven, code });
          }}
        >
          <CodeField recovery value={code} onChange={setCode} />
          <Button
            fullWidth
            size="large"
            type="submit"
            variant="contained"
            color="inherit"
            disabled={!code.trim() || busy}
          >
            Sign in
          </Button>
          <Button
            onClick={() => {
              startOver();
              setLoginError('');
            }}
          >
            Back
          </Button>
        </Stack>
      )}
    </Stack>
  );

  return (
    <Box
      sx={{
        ...bgGradient({
          color: alpha(theme.palette.background.default, 0.9),
          imgUrl: '/assets/background/overlay_4.jpg',
        }),
        minHeight: '100vh',
      }}
    >
      <Logo
        sx={{
          position: 'fixed',
          top: { xs: 16, md: 24 },
          left: { xs: 16, md: 24 },
        }}
      />

      <Stack
        sx={{
          alignItems: 'center',
          justifyContent: 'center',
          minHeight: '100vh',
        }}
      >
        <Card
          sx={{
            p: 5,
            width: 1,
            maxWidth: 420,
          }}
        >
          <Stack
            direction="row"
            sx={{
              alignItems: 'center',
              justifyContent: 'space-between',
            }}
          >
            <Typography variant="h4">Sign in to Agartha</Typography>
            <img src="/assets/logo.svg" alt="Agartha logo" style={{ width: 96, height: 96 }} />
          </Stack>

          {renderSecondFactor || (
            <>
              <Typography variant="body2" sx={{ mt: 2, mb: 5 }}>
                Don’t have a login?
                <Link variant="subtitle2" sx={{ ml: 0.5 }} href={GetStartedURL}>
                  Get started
                </Link>
              </Typography>

              {services.length > 0 && (
                <Stack spacing={2}>
                  {services.map(({ method, name }) => (
                    <Button
                      key={method}
                      fullWidth
                      size="large"
                      variant="outlined"
                      color="inherit"
                      href={`/auth/${method}/login`}
                    >
                      Sign in with {name}
                    </Button>
                  ))}
                </Stack>
              )}

              {(services.length === 0 || authMethods.length > 0) && (
                <>
                  <Divider sx={{ my: 3 }}>
                    <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                      OR
                    </Typography>
                  </Divider>

                  {renderForm}
                </>
              )}
            </>
          )}

          {message && (
            <Typography role="alert" color="error" sx={{ mt: 2 }}>
              {message}
            </Typography>
          )}

          <Divider sx={{ my: 3 }} />

          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            Version: {Version}
          </Typography>
        </Card>
      </Stack>
    </Box>
  );
};

export default LoginView;
