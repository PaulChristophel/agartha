import { Helmet } from 'react-helmet-async';

import { PlaybooksView } from 'src/sections/playbooks';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function PlaybooksPage() {
  return (
    <>
      <Helmet>
        <title> Playbooks | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <PlaybooksView />
      </AuthWrapper>
    </>
  );
}
