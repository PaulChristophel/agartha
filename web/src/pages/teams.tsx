import { Helmet } from 'react-helmet-async';

import { TeamsView } from 'src/sections/teams';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function TeamsPage() {
  return (
    <>
      <Helmet>
        <title> Teams | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <TeamsView />
      </AuthWrapper>
    </>
  );
}
