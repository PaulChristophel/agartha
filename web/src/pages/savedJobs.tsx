import { Helmet } from 'react-helmet-async';

import { SavedJobsView } from 'src/sections/savedJobs';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function SavedJobsPage() {
  return (
    <>
      <Helmet>
        <title> Saved jobs | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <SavedJobsView />
      </AuthWrapper>
    </>
  );
}
