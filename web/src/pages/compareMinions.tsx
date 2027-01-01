import { Helmet } from 'react-helmet-async';

import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';
import { CompareMinionsView } from 'src/sections/compareMinions';

// ----------------------------------------------------------------------

export default function CompareMinionsPage() {
  return (
    <>
      <Helmet>
        <title> Compare minions | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <CompareMinionsView />
      </AuthWrapper>
    </>
  );
}
