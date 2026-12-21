import { Link as RouterLink } from 'react-router-dom';

import Link from '@mui/material/Link';

interface HelpLinkProps {
  /** A guide, with an anchor if needed, such as devices#set-up-a-runner. */
  to: string;
  children: React.ReactNode;
}

/** Leads to a guide in a new tab, so that nothing typed on the page is lost. */
export default function HelpLink({ to, children }: HelpLinkProps) {
  return (
    <Link component={RouterLink} to={`/help/${to}`} target="_blank" rel="noopener">
      {children}
    </Link>
  );
}
