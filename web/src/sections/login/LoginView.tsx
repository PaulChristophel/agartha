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
import { login, getSession, getAuthMethods } from 'src/api/auth.ts';
import { Version, GetStartedURL, ForgotPasswordURL } from 'src/config.ts';

import Logo from 'src/components/logo';

import { takePage } from './returnPath.ts';

const SSO_ERRORS: Record<string, string> = {
  expired: 'This sign-in took too long or was started elsewhere. Try again.',
  denied: 'The sign-in service refused to sign you in.',
  unavailable: 'The sign-in service can’t be reached. Try again later.',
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

  const handleSubmit = async (event: React.SyntheticEvent) => {
    event.preventDefault();
    const username = (document.querySelector('input[name="username"]') as HTMLInputElement).value;
    const password = (document.querySelector('input[name="password"]') as HTMLInputElement).value;

    try {
      setLoginError('');
      await login({
        username,
        password,
        method: effectiveAuthMethod,
      });
      await openSession();
    } catch (err) {
      console.error('Login error:', err);
      setLoginError(
        isApiError(err) && err.status === 429
          ? errorMessage(err)
          : 'Unable to sign in. Check your credentials and try again.'
      );
    }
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

  return (
    <Box
      sx={{
        ...bgGradient({
          color: alpha(theme.palette.background.default, 0.9),
          imgUrl: '/assets/background/overlay_4.jpg',
        }),
        height: 1,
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
          height: 1,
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
