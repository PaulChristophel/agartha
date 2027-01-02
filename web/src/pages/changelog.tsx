import { Helmet } from 'react-helmet-async';

import { ChangelogView } from 'src/sections/changelog';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function ChangelogPage() {
  return (
    <>
      <Helmet>
        <title> Changelog | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <ChangelogView />
      </AuthWrapper>
    </>
  );
}
