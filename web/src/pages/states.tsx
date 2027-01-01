import { Helmet } from 'react-helmet-async';

import { TreesView } from 'src/sections/saltTrees';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function StatesPage() {
  return (
    <>
      <Helmet>
        <title> States | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <TreesView kind="states" />
      </AuthWrapper>
    </>
  );
}
