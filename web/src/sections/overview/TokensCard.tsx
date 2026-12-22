import React from 'react';

import { useApiTokens } from 'src/hooks/tokens/useApiTokens.ts';

import formatTime from 'src/utils/formatTime.ts';
import { fToNow } from 'src/utils/format-time.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

/** The user's API tokens that expire within a week. Scripts that use them stop working then. */
const TokensCard: React.FC = () => {
  const { data = [], isPending, error } = useApiTokens();
  const soon = data
    .filter((token) => token.expiresSoon)
    .sort((a, b) => Date.parse(a.expires_at!) - Date.parse(b.expires_at!));
  return (
    <DashboardCard
      title="Expiring soon"
      more={{ to: '/preferences', label: 'Preferences' }}
      isPending={isPending}
      error={error}
      isEmpty={soon.length === 0}
      empty="None of your API tokens expires within a week."
    >
      <CardList
        items={soon.map((token) => ({
          key: token.id,
          label: `API token ${token.name}`,
          to: '/preferences',
          detail: (
            <span title={formatTime(token.expires_at!)}>
              Expires {fToNow(token.expires_at)}
              {token.last_used_at ? `, last used ${fToNow(token.last_used_at)}` : ', never used'}
            </span>
          ),
          tone: 'warning' as const,
        }))}
      />
    </DashboardCard>
  );
};

export default TokensCard;
