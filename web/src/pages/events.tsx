import { Helmet } from 'react-helmet-async';

import Alert from '@mui/material/Alert';

import { isFullAccess, useSaltAccess } from 'src/api/saltAccess.ts';

import { EventsView } from 'src/sections/events';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

function Events() {
  const access = useSaltAccess();
  // Events name no single minion, so the server only shows them to users who can read all.
  if (access && !isFullAccess(access)) {
    return <Alert severity="info">Events are only for users who can manage all minions.</Alert>;
  }
  return <EventsView />;
}

export default function EventsPage() {
  return (
    <>
      <Helmet>
        <title> Events | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <Events />
      </AuthWrapper>
    </>
  );
}
