import { Helmet } from 'react-helmet-async';

import { TreeView } from 'src/sections/saltTrees';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function StatesDetailPage() {
  return (
    <>
      <Helmet>
        <title> States | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <TreeView kind="states" />
      </AuthWrapper>
    </>
  );
}
