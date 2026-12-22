import React from 'react';

import { useAuditLog } from 'src/hooks/auditLog/useAuditLog.ts';

import { fToNow } from 'src/utils/format-time.ts';

import { useSession } from 'src/api/session.ts';

import { actionLabel } from 'src/sections/auditLog/actions.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

const QUERY = { page: 1, per_page: 6 };

/** The latest entries of the audit log. Only superusers may read it, so only they see the card. */
const ActivityCard: React.FC = () => {
  const superuser = useSession().authUser?.is_superuser ?? false;
  const { data, isPending, error } = useAuditLog(QUERY, superuser);
  if (!superuser) return null;
  const entries = data?.results ?? [];
  return (
    <DashboardCard
      title="Recent activity"
      more={{ to: '/audit-log', label: 'Audit log' }}
      isPending={isPending}
      error={error}
      isEmpty={entries.length === 0}
      empty="The audit log is empty."
    >
      <CardList
        items={entries.map((entry) => ({
          key: entry.id,
          label: [
            actionLabel(entry.action),
            entry.action.startsWith('auth.') ? entry.details.reason : entry.summary,
          ]
            .filter(Boolean)
            .join(': '),
          detail: `${entry.known ? entry.username : `${entry.username || 'Someone'} (unknown)`} · ${fToNow(entry.time)}${entry.status >= 400 ? ` · failed (${entry.status})` : ''}`,
          tone: entry.status >= 400 ? ('error' as const) : undefined,
        }))}
      />
    </DashboardCard>
  );
};

export default ActivityCard;
