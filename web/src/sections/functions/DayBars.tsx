import React from 'react';
import type { TooltipContentProps } from 'recharts';
import { Bar, XAxis, YAxis, Tooltip, BarChart, CartesianGrid, ResponsiveContainer } from 'recharts';

import Box from '@mui/material/Box';
import Paper from '@mui/material/Paper';
import { useTheme } from '@mui/material/styles';
import Typography from '@mui/material/Typography';

import type { FunctionDay } from 'src/hooks/saltReturn/useFunctionHistory.ts';

import { failedShare } from './history.ts';

const formatDay = (day: string, options: Intl.DateTimeFormatOptions = {}) =>
  new Date(`${day}T00:00:00`).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    ...options,
  });

const DayDetails = ({ active, payload }: Partial<TooltipContentProps>) => {
  const day = payload?.[0]?.payload as FunctionDay | undefined;
  if (!active || !day) return null;
  return (
    <Paper elevation={4} sx={{ p: 1.5 }}>
      <Typography variant="subtitle2">{formatDay(day.day, { year: 'numeric' })}</Typography>
      <Typography variant="body2">
        Failed: {day.failed.toLocaleString()} ({failedShare(day.succeeded, day.failed)})
      </Typography>
      <Typography variant="body2">Succeeded: {day.succeeded.toLocaleString()}</Typography>
      <Typography variant="caption" sx={{ color: 'text.secondary' }}>
        Click to see the returns
      </Typography>
    </Paper>
  );
};

interface DayBarsProps {
  title: string;
  days: FunctionDay[];
  value: (day: FunctionDay) => number;
  color: 'error' | 'primary';
  onPick: (day: string) => void;
}

/** Shows one number per day. Failures get their own chart, since they'd hardly show among all runs. */
const DayBars: React.FC<DayBarsProps> = ({ title, days, value, color, onPick }) => {
  const theme = useTheme();
  const axis = {
    stroke: theme.palette.divider,
    tickLine: false,
    tick: { fill: theme.palette.text.secondary, fontSize: 12 },
  };
  return (
    <Box
      component="figure"
      sx={{ m: 0, p: 1.5, border: 1, borderRadius: 1, borderColor: 'divider' }}
    >
      <Typography component="figcaption" variant="body2" sx={{ mb: 1 }}>
        {title}
      </Typography>
      <ResponsiveContainer width="100%" height={160}>
        <BarChart
          data={days}
          margin={{ top: 4, right: 12, bottom: 0, left: 0 }}
          style={{ cursor: 'pointer' }}
          onClick={({ activeLabel }) => activeLabel && onPick(String(activeLabel))}
        >
          <CartesianGrid vertical={false} stroke={theme.palette.divider} />
          <XAxis
            {...axis}
            dataKey="day"
            minTickGap={48}
            tickFormatter={(day: string) => formatDay(day)}
          />
          <YAxis
            {...axis}
            axisLine={false}
            width={56}
            tickCount={4}
            allowDecimals={false}
            tickFormatter={(count: number) => count.toLocaleString()}
          />
          <Tooltip content={DayDetails} cursor={{ fill: theme.palette.action.hover }} />
          <Bar
            dataKey={value}
            fill={theme.palette[color].main}
            maxBarSize={24}
            radius={days.length > 60 ? 0 : [4, 4, 0, 0]}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </Box>
  );
};

export default DayBars;
