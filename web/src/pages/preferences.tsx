import { Helmet } from 'react-helmet-async';

import { PreferencesView } from 'src/sections/preferences';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function PreferencesPage() {
  return (
    <>
      <Helmet>
        <title> Preferences | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <PreferencesView />
      </AuthWrapper>
    </>
  );
}
