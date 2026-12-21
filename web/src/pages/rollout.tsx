import { Helmet } from 'react-helmet-async';

import { RolloutView } from 'src/sections/rollouts';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function RolloutPage() {
  return (
    <>
      <Helmet>
        <title> Rollout | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <RolloutView />
      </AuthWrapper>
    </>
  );
}
