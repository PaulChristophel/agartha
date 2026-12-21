import { Helmet } from 'react-helmet-async';

import { HelpView } from 'src/sections/help';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function HelpPage() {
  return (
    <>
      <Helmet>
        <title> Help | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <HelpView />
      </AuthWrapper>
    </>
  );
}
