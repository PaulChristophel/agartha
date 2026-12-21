import { Helmet } from 'react-helmet-async';

import { DevicesView } from 'src/sections/inventories';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function DevicesPage() {
  return (
    <>
      <Helmet>
        <title> Devices | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <DevicesView />
      </AuthWrapper>
    </>
  );
}
