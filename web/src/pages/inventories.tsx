import { Helmet } from 'react-helmet-async';

import { InventoriesView } from 'src/sections/inventories';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function InventoriesPage() {
  return (
    <>
      <Helmet>
        <title> Inventories | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <InventoriesView />
      </AuthWrapper>
    </>
  );
}
