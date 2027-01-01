import { Helmet } from 'react-helmet-async';

import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';
import FunctionsView from 'src/sections/functions/FunctionsView.tsx';

export default function FunctionsPage() {
  return (
    <>
      <Helmet>
        <title> Functions over time | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <FunctionsView />
      </AuthWrapper>
    </>
  );
}
