import { Helmet } from 'react-helmet-async';

import { AdminView } from 'src/sections/admin';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function AdminPage() {
  return (
    <>
      <Helmet>
        <title> Administration | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <AdminView />
      </AuthWrapper>
    </>
  );
}
