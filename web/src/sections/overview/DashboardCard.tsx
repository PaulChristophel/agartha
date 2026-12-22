import React from 'react';
import { Link as RouterLink } from 'react-router-dom';

import Card from '@mui/material/Card';
import Link from '@mui/material/Link';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

interface DashboardCardProps {
  title: string;
  /** A page with more, shown next to the title. */
  more?: { to: string; label: string };
  isPending?: boolean;
  error?: unknown;
  /** Shown when there is nothing to list. */
  empty?: string;
  isEmpty?: boolean;
  children?: React.ReactNode;
}

/** The frame of a card on the dashboard. */
const DashboardCard: React.FC<DashboardCardProps> = ({
  title,
  more,
  isPending,
  error,
  empty,
  isEmpty,
  children,
}) => (
  <Card sx={{ px: 3, py: 3, borderRadius: 2, height: '100%' }}>
    <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'baseline', mb: 1 }}>
      <Typography variant="h6">{title}</Typography>
      {more && (
        <Link component={RouterLink} to={more.to} variant="body2">
          {more.label}
        </Link>
      )}
    </Stack>
    {isPending ? (
      <CircularProgress size={20} />
    ) : error ? (
      <Alert severity="error">{errorMessage(error)}</Alert>
    ) : isEmpty ? (
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {empty}
      </Typography>
    ) : (
      children
    )}
  </Card>
);

export default DashboardCard;
