import React from 'react';
import type { TooltipProps } from 'recharts';
import { Pie, Cell, Legend, Tooltip, PieChart, ResponsiveContainer } from 'recharts';
import type { NameType, ValueType } from 'recharts/types/component/DefaultTooltipContent';

import { Theme, SxProps } from '@mui/material/styles';
import {
  Card,
  Table,
  Paper,
  TableRow,
  TableBody,
  TableCell,
  Typography,
  TableContainer,
  CircularProgress,
} from '@mui/material';

import { useConformities } from 'src/hooks/conformity/useConformities.ts';

import { STATUSES } from '../conformity/status.ts';

interface ConformityWidgetProps {
  sx?: SxProps<Theme>;
  [key: string]: unknown; // To allow other props
}

const COLORS = ['#0088FE', '#FF8042', '#D32F2F', '#9E9E9E'];

const ConformityWidget: React.FC<ConformityWidgetProps> = ({ sx, ...other }) => {
  const conforming = useConformities({ status: 'conforming', limit: 1, page: 1 });
  const nonConforming = useConformities({ status: 'non_conforming', limit: 1, page: 1 });
  const failedToRun = useConformities({ status: 'failed_to_run', limit: 1, page: 1 });
  const noHighstate = useConformities({ status: 'no_highstate', limit: 1, page: 1 });
  const data = [
    { status: 'conforming' as const, query: conforming },
    { status: 'non_conforming' as const, query: nonConforming },
    { status: 'failed_to_run' as const, query: failedToRun },
    { status: 'no_highstate' as const, query: noHighstate },
  ].map(({ status, query }) => ({
    name: STATUSES[status].label,
    value: query.data?.paging.count ?? 0,
    isPending: query.isPending,
    error: query.error,
  }));
  const total = data.reduce((sum, { value }) => sum + value, 0);

  type TooltipFormatter = NonNullable<TooltipProps<ValueType, NameType>['formatter']>;

  const formatTooltipValue = React.useCallback<TooltipFormatter>(
    (value) => {
      if (typeof value !== 'number' || total === 0) {
        return '';
      }

      return `${((value / total) * 100).toFixed(2)}%`;
    },
    [total]
  );

  return (
    <Card
      sx={{
        px: 3,
        py: 3,
        borderRadius: 2,
        ...sx,
      }}
      {...other}
    >
      <Typography variant="h6" gutterBottom>
        Conformity
      </Typography>
      <TableContainer component={Paper}>
        <Table size="small">
          <TableBody>
            {data.some(({ error }) => error) ? (
              <TableRow>
                <TableCell colSpan={2} align="center">
                  <Typography color="error">Failed to load conformity data</Typography>
                </TableCell>
              </TableRow>
            ) : (
              data.map(({ name, value, isPending }) => (
                <TableRow key={name}>
                  <TableCell align="left">{name}</TableCell>
                  <TableCell align="right">
                    {isPending ? <CircularProgress size={20} /> : value}
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </TableContainer>
      <ResponsiveContainer width="100%" height={200}>
        <PieChart>
          <Pie
            data={data.map(({ name, value }) => ({ name, value }))}
            cx="50%"
            cy="50%"
            labelLine={false}
            outerRadius={80}
            fill="#8884d8"
            dataKey="value"
          >
            {data.map((_entry, index) => (
              <Cell key={`cell-${index}`} fill={COLORS[index % COLORS.length]} />
            ))}
          </Pie>
          <Tooltip formatter={formatTooltipValue} />
          <Legend />
        </PieChart>
      </ResponsiveContainer>
    </Card>
  );
};

export default ConformityWidget;
