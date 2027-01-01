import React from 'react';
import type { TooltipProps } from 'recharts';
import { Link as RouterLink } from 'react-router-dom';
import { Pie, Cell, Legend, Tooltip, PieChart, ResponsiveContainer } from 'recharts';
import type { NameType, ValueType } from 'recharts/types/component/DefaultTooltipContent';

import { Theme, SxProps } from '@mui/material/styles';
import {
  Card,
  Link,
  Table,
  Paper,
  TableRow,
  TableBody,
  TableCell,
  Typography,
  TableContainer,
  CircularProgress,
} from '@mui/material';

import { useConformitySummary } from 'src/hooks/conformity/useConformitySummary.ts';

import { STATUSES, STATUS_NAMES } from '../conformity/status.ts';

interface ConformityWidgetProps {
  sx?: SxProps<Theme>;
  [key: string]: unknown; // To allow other props
}

const COLORS = ['#0088FE', '#FF8042', '#D32F2F', '#9E9E9E'];

const ConformityWidget: React.FC<ConformityWidgetProps> = ({ sx, ...other }) => {
  const { data: summary, isPending, error } = useConformitySummary();
  const data = STATUS_NAMES.map((status) => ({
    status,
    name: STATUSES[status].label,
    value: summary?.[status] ?? 0,
  }));
  const total = summary?.total ?? 0;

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
            {error ? (
              <TableRow>
                <TableCell colSpan={2} align="center">
                  <Typography color="error">Failed to load conformity data</Typography>
                </TableCell>
              </TableRow>
            ) : (
              data.map(({ status, name, value }) => (
                <TableRow key={name}>
                  <TableCell align="left">
                    <Link component={RouterLink} to={`/conformity?status=${status}`}>
                      {name}
                    </Link>
                  </TableCell>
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
            data={data}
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
