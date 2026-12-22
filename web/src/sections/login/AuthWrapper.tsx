import { useEffect } from 'react';
import PropTypes from 'prop-types';
import { Navigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';

import { getSession } from 'src/api/auth.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { loadPreferences } from 'src/api/preferences.ts';
import { useSession, sessionStore } from 'src/api/session.ts';

interface AuthWrapperProps {
  children: React.ReactNode;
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
    return <Navigate to="/login" replace />;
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
