import React, { useState } from 'react';
import { useNavigate, useSearchParams, Link as RouterLink } from 'react-router-dom';

import Link from '@mui/material/Link';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Autocomplete from '@mui/material/Autocomplete';
import ToggleButton from '@mui/material/ToggleButton';
import TableContainer from '@mui/material/TableContainer';
import TablePagination from '@mui/material/TablePagination';
import CircularProgress from '@mui/material/CircularProgress';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import { useFunctionHistory } from 'src/hooks/saltReturn/useFunctionHistory.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';
import { functionLabel } from 'src/utils/saltFunctions.ts';

import DayBars from './DayBars.tsx';
import {
  chooses,
  firstDay,
  fillDays,
  byFailures,
  failedShare,
  returnsPath,
  ALL_RUNNERS,
} from './history.ts';

const PERIODS = [30, 90, 365];
const ROWS = 25;

const nameOf = (fun: string) => (fun === ALL_RUNNERS ? 'All runners' : functionLabel(fun));

/** Shows how often functions ran and failed over time, to notice when more of them fail. */
const FunctionsView: React.FC = () => {
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const [page, setPage] = useState(0);
  const chosen = params.getAll('fun');
  const days = PERIODS.find((period) => String(period) === params.get('days')) ?? PERIODS[0];
  const { data, error, isPending } = useFunctionHistory(days, chosen);

  const change = (nextDays: number, functions: string[]) => {
    const next = new URLSearchParams();
    if (nextDays !== PERIODS[0]) next.set('days', String(nextDays));
    functions.forEach((fun) => next.append('fun', fun));
    setPage(0);
    setParams(next, { replace: true });
  };

  const rows = (data?.functions ?? [])
    .filter((row) => chooses(chosen, row.fun) && row.succeeded + row.failed + row.failed_before > 0)
    .sort(byFailures);
  // Counts that only began within the days before would make everything look like an increase.
  const comparable = Boolean(data?.since && data.since <= firstDay(2 * days));
  const filled = data?.since ? fillDays(data.days, days, data.since) : [];
  const failed = filled.reduce((sum, day) => sum + day.failed, 0);
  const runs = filled.reduce((sum, day) => sum + day.failed + day.succeeded, 0);
  const failedBefore = rows.reduce((sum, row) => sum + row.failed_before, 0);

  return (
    <Stack spacing={2}>
      <Typography variant="h4">Functions over time</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        How often functions ran and failed. Each minion that ran a function counts once. The numbers
        are up to 15 minutes old, and stay when old returns are deleted.
      </Typography>
      <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
        <Autocomplete
          multiple
          freeSolo
          fullWidth
          size="small"
          value={chosen}
          options={[ALL_RUNNERS, ...(data?.functions ?? []).map((row) => row.fun)]}
          getOptionLabel={nameOf}
          onChange={(_, value) =>
            change(days, [...new Set(value.map((fun) => fun.trim()).filter(Boolean))])
          }
          renderInput={(input) => (
            <TextField
              {...input}
              label="Functions"
              placeholder={chosen.length === 0 ? 'All functions' : undefined}
              helperText="Choose some, or type the beginning of names, such as state.*, and press Enter"
            />
          )}
        />
        <ToggleButtonGroup
          exclusive
          size="small"
          value={days}
          aria-label="Period"
          onChange={(_, value: number | null) => value && change(value, chosen)}
          sx={{ flexShrink: 0, alignSelf: 'flex-start' }}
        >
          {PERIODS.map((period) => (
            <ToggleButton key={period} value={period}>
              {period} days
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </Stack>
      {isPending && <CircularProgress />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {data && !data.since && (
        <Alert severity="info">
          There are no counts. Agartha makes the first ones within minutes after it starts. Only
          people who may read the jobs of all minions see them.
        </Alert>
      )}
      {data?.since && (
        <>
          <DayBars
            title={`Failed: ${failed.toLocaleString()} of ${runs.toLocaleString()} (${failedShare(runs - failed, failed)})${
              comparable ? `, ${failedBefore.toLocaleString()} in the ${days} days before` : ''
            }`}
            days={filled}
            value={(day) => day.failed}
            color="error"
            onPick={(day) => navigate(returnsPath(chosen, day, day, true))}
          />
          <DayBars
            title={`All runs: ${runs.toLocaleString()}`}
            days={filled}
            value={(day) => day.succeeded + day.failed}
            color="primary"
            onPick={(day) => navigate(returnsPath(chosen, day, day))}
          />
          <Paper variant="outlined">
            <TableContainer>
              <Table size="small" aria-label="Functions">
                <TableHead>
                  <TableRow>
                    <TableCell>Function</TableCell>
                    <TableCell align="right">Failed</TableCell>
                    {comparable && <TableCell align="right">{days} days before</TableCell>}
                    <TableCell align="right">Runs</TableCell>
                    <TableCell align="right">Failed share</TableCell>
                    <TableCell />
                  </TableRow>
                </TableHead>
                <TableBody>
                  {rows.slice(page * ROWS, (page + 1) * ROWS).map((row) => (
                    <TableRow key={row.fun} hover>
                      <TableCell>
                        <Link
                          component="button"
                          onClick={() => change(days, [row.fun])}
                          sx={{ textAlign: 'left', overflowWrap: 'anywhere' }}
                        >
                          {functionLabel(row.fun)}
                        </Link>
                      </TableCell>
                      <TableCell align="right">
                        {row.failed > 0 ? (
                          <Link
                            component={RouterLink}
                            to={returnsPath([row.fun], firstDay(days), '', true)}
                            aria-label={`${row.failed.toLocaleString()} failed returns of ${functionLabel(row.fun)}`}
                          >
                            {row.failed.toLocaleString()}
                          </Link>
                        ) : (
                          0
                        )}
                      </TableCell>
                      {comparable && (
                        <TableCell align="right">{row.failed_before.toLocaleString()}</TableCell>
                      )}
                      <TableCell align="right">
                        {(row.succeeded + row.failed).toLocaleString()}
                      </TableCell>
                      <TableCell align="right">{failedShare(row.succeeded, row.failed)}</TableCell>
                      <TableCell align="right">
                        <Link
                          component={RouterLink}
                          to={returnsPath([row.fun], firstDay(days))}
                          aria-label={`Returns of ${functionLabel(row.fun)}`}
                        >
                          Returns
                        </Link>
                      </TableCell>
                    </TableRow>
                  ))}
                  {rows.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={6}>None of these functions ran.</TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </TableContainer>
            {rows.length > ROWS && (
              <TablePagination
                component="div"
                count={rows.length}
                page={page}
                rowsPerPage={ROWS}
                rowsPerPageOptions={[ROWS]}
                onPageChange={(_, next) => setPage(next)}
              />
            )}
          </Paper>
        </>
      )}
    </Stack>
  );
};

export default FunctionsView;
