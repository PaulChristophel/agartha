import { Link } from 'react-router-dom';
import React, { useMemo, useState } from 'react';

import Typography from '@mui/material/Typography';

import { useMyRuns } from 'src/hooks/runs/useRuns.ts';
import useReturnPaginated from 'src/hooks/saltReturn/useReturnPaginated.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';
import { fDate, fToNow } from 'src/utils/format-time.ts';

import CardList from './CardList.tsx';
import { DAY, runPage } from './cards.ts';
import DashboardCard from './DashboardCard.tsx';

const LISTED = 5;

/** The user's runs that failed in the last day, and the failed returns of Salt jobs then. */
const FailuresCard: React.FC = () => {
  // Fixed while the page is open, so that the count is asked for once.
  const [since] = useState(() => new Date(Date.now() - DAY).toISOString());
  const { data = [], isPending, error } = useMyRuns();
  const returnsQuery = useMemo(() => ({ success: false, since }), [since]);
  const returns = useReturnPaginated(returnsQuery, 1, 1);
  const failed = data.filter(
    (run) => run.state === 'failed' && new Date(run.created_at).getTime() >= Date.parse(since)
  );
  const failedReturns = returns.totalCount ?? 0;
  return (
    <DashboardCard
      title="Recent failures"
      isPending={isPending}
      error={error}
      isEmpty={failed.length === 0 && !returns.isLoading && !returns.error && failedReturns === 0}
      empty="Nothing failed in the last 24 hours."
    >
      <CardList
        items={failed.slice(0, LISTED).map((run) => ({
          key: run.id,
          label: run.name,
          to: runPage(run),
          detail: `${run.message || 'Failed'} · ${fToNow(run.finished_at ?? run.created_at)}`,
          tone: 'error' as const,
        }))}
        more={
          <>
            {failed.length > LISTED && `${failed.length - LISTED} more of your runs failed. `}
            {returns.error && (
              <Typography component="span" variant="inherit" color="error">
                Couldn’t check for failed Salt returns: {errorMessage(returns.error)}
              </Typography>
            )}
            {failedReturns > 0 && (
              // The Returns page shows its times as the date picker reads them, in local time.
              <Link
                to={`/returns/?success=false&since=${encodeURIComponent(fDate(since, "yyyy-MM-dd'T'HH:mm"))}`}
              >
                {failedReturns} failed Salt {failedReturns === 1 ? 'return' : 'returns'} in the last
                24 hours
              </Link>
            )}
          </>
        }
      />
    </DashboardCard>
  );
};

export default FailuresCard;
