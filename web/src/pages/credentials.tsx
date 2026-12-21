import { Helmet } from 'react-helmet-async';

import { CredentialsView } from 'src/sections/credentials';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function CredentialsPage() {
  return (
    <>
      <Helmet>
        <title> Credentials | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <CredentialsView />
      </AuthWrapper>
    </>
  );
}
