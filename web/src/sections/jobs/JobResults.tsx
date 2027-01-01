import { Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';

import type { JobCounts } from 'src/hooks/jid/useJobCounts.ts';

interface JobResultsProps {
  jid: string;
  counts: JobCounts;
}

/** How a job went on its minions. Counts of zero are left out. */
export default function JobResults({ jid, counts }: JobResultsProps) {
  const { successful, failed, pending } = counts;
  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', columnGap: 1.5, whiteSpace: 'nowrap' }}>
      {successful > 0 && <Box sx={{ color: 'success.main' }}>{successful} succeeded</Box>}
      {failed > 0 && (
        <Link
          component={RouterLink}
          to={`/returns?jid=${encodeURIComponent(jid)}&success=false`}
          color="error"
        >
          {failed} failed
        </Link>
      )}
      {Boolean(pending) && <Box sx={{ color: 'text.secondary' }}>{pending} no answer</Box>}
    </Box>
  );
}
