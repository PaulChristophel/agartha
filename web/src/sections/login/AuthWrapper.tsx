import { useEffect } from 'react';
import PropTypes from 'prop-types';
import { useQuery } from '@tanstack/react-query';
import { Navigate, useLocation } from 'react-router-dom';

import { getSession } from 'src/api/auth.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { loadPreferences } from 'src/api/preferences.ts';
import { useSession, sessionStore } from 'src/api/session.ts';

import { forgetPage, rememberPage } from './returnPath.ts';

interface AuthWrapperProps {
  children: React.ReactNode;
}

/** Asks to sign in, and then comes back to this page unless the user chose to leave. */
function ToLogin() {
  const { signedOut } = useSession();
  const { pathname, search, hash } = useLocation();
  const page = `${pathname}${search}${hash}`;
  useEffect(() => {
    if (signedOut) forgetPage();
    else rememberPage(page);
  }, [page, signedOut]);
  return <Navigate to="/login" replace />;
}

// Authentication wrapper component
const AuthWrapper: React.FC<AuthWrapperProps> = ({ children }) => {
  const { status } = useSession();
  const { data, isPending, isError } = useQuery({
    queryKey: queryKeys.auth.session(),
    queryFn: ({ signal }) => getSession(signal),
  });

  // Pages start with these. If they can't be loaded, the defaults do.
  const { isPending: isLoadingPreferences } = useQuery({
    queryKey: queryKeys.preferences.all(),
    queryFn: ({ signal }) => loadPreferences(signal),
    retry: false,
  });

  useEffect(() => {
    if (data) sessionStore.setAuthenticated(data);
  }, [data]);
  if (isPending) return null;
  if (isError || status === 'anonymous') {
    return <ToLogin />;
  }
  // The session is marked in an effect, which runs after those of the pages. Pages that check it
  // wait until then, so they don't take the user for signed out.
  if (isLoadingPreferences || status !== 'authenticated') return null;

  return <>{children}</>;
};

AuthWrapper.propTypes = {
  children: PropTypes.element.isRequired,
};

export default AuthWrapper;
