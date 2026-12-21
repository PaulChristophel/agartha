import Alert from '@mui/material/Alert';

import { useSaltAccess } from 'src/api/saltAccess.ts';

import HelpLink from './HelpLink.tsx';

const SHOWN = 5;

interface AccessNoteProps {
  /** What the page lists. */
  of: 'minions' | 'jobs';
}

/** Says why a page doesn't list everything. Shows nothing to users who can read it all. */
export default function AccessNote({ of }: AccessNoteProps) {
  const access = useSaltAccess();
  if (!access || (of === 'minions' ? access.all_minions : access.all_jobs)) return null;

  const { targets } = access;
  const more = targets.length - SHOWN;
  return (
    <Alert severity="info" sx={{ mb: 2 }}>
      {targets.length === 0
        ? 'Salt doesn’t let you manage any minions, so there is nothing to show here.'
        : `You only see the minions that Salt lets you manage: ${targets.slice(0, SHOWN).join(', ')}${
            more > 0 ? ` and ${more} more` : ''
          }.`}{' '}
      <HelpLink to="permissions#why-dont-i-see-a-minion">Why?</HelpLink>
    </Alert>
  );
}
