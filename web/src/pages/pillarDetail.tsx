import { Helmet } from 'react-helmet-async';

import { TreeView } from 'src/sections/saltTrees';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function PillarDetailPage() {
  return (
    <>
      <Helmet>
        <title> Pillar | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <TreeView kind="pillar" />
      </AuthWrapper>
    </>
  );
}
