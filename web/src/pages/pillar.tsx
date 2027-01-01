import { Helmet } from 'react-helmet-async';

import { TreesView } from 'src/sections/saltTrees';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function PillarPage() {
  return (
    <>
      <Helmet>
        <title> Pillar | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <TreesView kind="pillar" />
      </AuthWrapper>
    </>
  );
}
