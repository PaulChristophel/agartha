import { Helmet } from 'react-helmet-async';

import { AuditLogView } from 'src/sections/auditLog';
import AuthWrapper from 'src/sections/login/AuthWrapper.tsx';

// ----------------------------------------------------------------------

export default function AuditLogPage() {
  return (
    <>
      <Helmet>
        <title> Audit log | Agartha </title>
      </Helmet>

      <AuthWrapper>
        <AuditLogView />
      </AuthWrapper>
    </>
  );
}
