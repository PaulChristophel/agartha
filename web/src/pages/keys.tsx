import { Helmet } from 'react-helmet-async';

import { KeysView } from 'src/sections/keys';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function KeysPage() {
  return (
    <>
      <Helmet>
        <title> Keys | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <KeysView />
      </AuthWrapper>
    </>
  );
}
