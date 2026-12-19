import { Helmet } from 'react-helmet-async';

import { PlaybookView } from 'src/sections/playbooks';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function PlaybookPage() {
  return (
    <>
      <Helmet>
        <title> Playbook | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <PlaybookView />
      </AuthWrapper>
    </>
  );
}
