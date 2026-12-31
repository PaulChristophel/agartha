import { Helmet } from 'react-helmet-async';

import Alert from '@mui/material/Alert';

import { eventsRefusal, useSaltAccess } from 'src/api/saltAccess.ts';

import { LiveEventsView } from 'src/sections/events';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

function LiveEvents() {
  const refusal = eventsRefusal(useSaltAccess());
  // Events name no single minion, so the server only shows them to users who can read all.
  if (refusal) return <Alert severity="info">{refusal}</Alert>;
  return <LiveEventsView />;
}

export default function LiveEventsPage() {
  return (
    <>
      <Helmet>
        <title> Live Events | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <LiveEvents />
      </AuthWrapper>
    </>
  );
}
