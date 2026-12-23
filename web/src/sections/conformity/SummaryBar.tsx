import React from 'react';

import Box from '@mui/material/Box';
import ButtonBase from '@mui/material/ButtonBase';
import Typography from '@mui/material/Typography';

import type { ConformityStatus } from 'src/hooks/conformity/useConformities.ts';
import type { ConformitySummary } from 'src/hooks/conformity/useConformitySummary.ts';

import { STATUSES } from './status.ts';

export interface SummaryFilter {
  status?: ConformityStatus;
  changed?: true;
  stale?: true;
}

interface SummaryBarProps {
  summary: ConformitySummary;
  current: SummaryFilter;
  /** Replaces all filters, so that the table shows as many minions as the total says. */
  onSelect: (filter: SummaryFilter) => void;
}

const SummaryBar: React.FC<SummaryBarProps> = ({ summary, current, onSelect }) => {
  const byStatus = (status: ConformityStatus, color: string) => ({
    label: STATUSES[status].label,
    count: summary[status],
    color,
    filter: { status },
    isActive: current.status === status,
  });
  const tiles: {
    label: string;
    count: number;
    color: string;
    filter: SummaryFilter;
    isActive: boolean;
  }[] = [
    {
      label: 'All minions',
      count: summary.total,
      color: 'text.primary',
      filter: {},
      isActive: !current.status && !current.changed && !current.stale,
    },
    byStatus('failed_to_run', 'error.main'),
    byStatus('non_conforming', 'error.main'),
    byStatus('no_highstate', 'text.primary'),
    byStatus('conforming', 'success.main'),
    {
      label: 'Changed',
      count: summary.changed,
      color: 'warning.main',
      filter: { changed: true },
      isActive: Boolean(current.changed),
    },
    {
      label: `Stale (over ${summary.stale_days} days)`,
      count: summary.stale,
      color: 'warning.main',
      filter: { stale: true },
      isActive: Boolean(current.stale),
    },
  ];

  return (
    <Box
      role="group"
      aria-label="Summary"
      sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, mb: 2 }}
    >
      {tiles.map(({ label, count, color, filter, isActive }) => (
        <ButtonBase
          key={label}
          aria-pressed={isActive}
          onClick={() => onSelect(isActive ? {} : filter)}
          sx={{
            flex: '1 1 130px',
            flexDirection: 'column',
            alignItems: 'flex-start',
            justifyContent: 'flex-start',
            textAlign: 'left',
            p: 1.5,
            border: 1,
            borderRadius: 1,
            borderColor: isActive ? 'primary.main' : 'divider',
            bgcolor: isActive ? 'action.selected' : 'background.paper',
            '&:hover': { bgcolor: 'action.hover' },
            '&.Mui-focusVisible': { outline: 2, outlineColor: 'primary.main' },
          }}
        >
          <Typography variant="h5" component="span" sx={{ color: count ? color : 'text.disabled' }}>
            {count}
          </Typography>
          <Typography variant="body2" component="span">
            {label}
          </Typography>
        </ButtonBase>
      ))}
    </Box>
  );
};

export default SummaryBar;
