import { Helmet } from 'react-helmet-async';

import { SchedulesView } from 'src/sections/schedules';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function SchedulesPage() {
  return (
    <>
      <Helmet>
        <title> Schedules | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <SchedulesView />
      </AuthWrapper>
    </>
  );
}
