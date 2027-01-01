import React from 'react';
import type { TooltipContentProps } from 'recharts';
import {
  Line,
  XAxis,
  YAxis,
  Tooltip,
  LineChart,
  CartesianGrid,
  ResponsiveContainer,
} from 'recharts';

import Box from '@mui/material/Box';
import Paper from '@mui/material/Paper';
import { useTheme } from '@mui/material/styles';
import Typography from '@mui/material/Typography';

import {
  type ConformityDay,
  useConformityHistory,
} from 'src/hooks/conformity/useConformityHistory.ts';

import { STATUSES, STATUS_NAMES } from './status.ts';

const DAY_MS = 24 * 60 * 60_000;

/** Days without a refresh take their space too, so the line doesn't look steeper than it is. */
const timeOf = ({ day }: ConformityDay) => Date.parse(`${day}T00:00:00`);

const share = ({ conforming, total }: ConformityDay) =>
  total > 0 ? Math.round((conforming / total) * 1000) / 10 : 0;

const formatDay = (time: number, options: Intl.DateTimeFormatOptions = {}) =>
  new Date(time).toLocaleDateString(undefined, { month: 'short', day: 'numeric', ...options });

const DayDetails = ({ active, payload }: Partial<TooltipContentProps>) => {
  const day = payload?.[0]?.payload as ConformityDay | undefined;
  if (!active || !day) return null;
  return (
    <Paper elevation={4} sx={{ p: 1.5 }}>
      <Typography variant="subtitle2">
        {formatDay(timeOf(day), { year: 'numeric' })}: {share(day)}%
      </Typography>
      {STATUS_NAMES.map((status) => (
        <Typography key={status} variant="body2">
          {STATUSES[status].label}: {day[status]}
        </Typography>
      ))}
      <Typography variant="body2">All minions: {day.total}</Typography>
    </Paper>
  );
};

/** Shows the share of conforming minions over the last 90 days. */
const ConformityTrend: React.FC = () => {
  const theme = useTheme();
  const { data: history = [] } = useConformityHistory();
  // One day is no development, and people who can't see all minions get none.
  if (history.length < 2) return null;

  const first = history[0];
  const last = history[history.length - 1];
  const points = history.map((day) => ({ ...day, time: timeOf(day), share: share(day) }));
  const axis = {
    stroke: theme.palette.divider,
    tickLine: false,
    tick: { fill: theme.palette.text.secondary, fontSize: 12 },
  };
  return (
    <Box
      component="figure"
      sx={{ m: 0, mb: 2, p: 1.5, border: 1, borderRadius: 1, borderColor: 'divider' }}
    >
      <Typography component="figcaption" variant="body2" sx={{ mb: 1 }}>
        Conforming minions: {share(last)}%, from {share(first)}% on {formatDay(timeOf(first))}
      </Typography>
      <ResponsiveContainer width="100%" height={140}>
        <LineChart data={points} margin={{ top: 4, right: 12, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke={theme.palette.divider} />
          <XAxis
            {...axis}
            dataKey="time"
            type="number"
            scale="time"
            domain={['dataMin', 'dataMax']}
            allowDecimals={false}
            minTickGap={48}
            tickCount={Math.min(7, Math.round((timeOf(last) - timeOf(first)) / DAY_MS) + 1)}
            tickFormatter={(time: number) => formatDay(time)}
          />
          <YAxis
            {...axis}
            axisLine={false}
            width={44}
            tickCount={4}
            domain={[(lowest: number) => Math.max(0, Math.floor(lowest / 10) * 10), 100]}
            tickFormatter={(value: number) => `${value}%`}
          />
          <Tooltip content={DayDetails} cursor={{ stroke: theme.palette.text.secondary }} />
          <Line
            dataKey="share"
            stroke={theme.palette.primary.main}
            strokeWidth={2}
            dot={
              points.length < 15
                ? { r: 4, fill: theme.palette.primary.main, strokeWidth: 0 }
                : false
            }
            activeDot={{ r: 5 }}
            isAnimationActive={false}
          />
        </LineChart>
      </ResponsiveContainer>
    </Box>
  );
};

export default ConformityTrend;
