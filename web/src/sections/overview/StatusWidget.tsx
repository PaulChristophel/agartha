import React from 'react';
import { useQuery } from '@tanstack/react-query';

import { Theme, SxProps } from '@mui/material/styles';
import {
  Card,
  Chip,
  Table,
  Paper,
  Tooltip,
  TableRow,
  TableBody,
  TableCell,
  Typography,
  TableContainer,
  CircularProgress,
} from '@mui/material';

import useJidPaginated from 'src/hooks/jid/useJidPaginated.ts';
import useEventPaginated from 'src/hooks/saltEvent/useEventPaginated.ts';
import useReturnPaginated from 'src/hooks/saltReturn/useReturnPaginated.ts';

import { fShortenNumber } from 'src/utils/formatNumber.ts';

import { Version } from 'src/config.ts';
import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { isFullAccess, useSaltAccess } from 'src/api/saltAccess.ts';

import useStatus from './useStatus.ts';

interface StatusWidgetProps {
  sx?: SxProps<Theme>;
  [key: string]: unknown; // To allow other props
}

const LATEST = {};

interface Versions {
  salt: string;
  ansible: string;
  ansible_problem: string;
}

/** The server asks Salt once an hour, so the page needn't ask more often. */
const useVersions = () =>
  useQuery({
    queryKey: queryKeys.versions.all(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Versions>('/api/v1/netapi/versions', { signal })).data,
    staleTime: 60 * 60 * 1000,
  });

const EventsRow: React.FC = () => {
  const { isLoading, totalCount } = useEventPaginated(LATEST, 1, 1);
  return (
    <TableRow>
      <TableCell align="left">Events</TableCell>
      <TableCell align="right">
        {isLoading ? <CircularProgress size={20} /> : fShortenNumber(totalCount)}
      </TableCell>
    </TableRow>
  );
};

const StatusWidget: React.FC<StatusWidgetProps> = ({ sx, ...other }) => {
  const versions = useVersions();
  const { status, isStatusLoading } = useStatus();

  const queryParams = React.useMemo(() => ({}), []);

  const { isLoading: isJIDLoading, totalCount: totalJIDCount } = useJidPaginated(queryParams, 1, 1);
  const { isLoading: isReturnLoading, totalCount: totalReturnCount } = useReturnPaginated(
    queryParams,
    1,
    1
  );
  const fullAccess = isFullAccess(useSaltAccess());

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
        Status
      </Typography>
      <TableContainer component={Paper}>
        <Table size="small">
          <TableBody>
            {versions.error ? (
              <TableRow>
                <TableCell colSpan={2} align="center">
                  <Typography color="error">
                    Failed to get the Salt version: {versions.error.message}
                  </Typography>
                </TableCell>
              </TableRow>
            ) : (
              <>
                <TableRow>
                  <TableCell align="left">Salt Status</TableCell>
                  <TableCell align="right">
                    {isStatusLoading ? (
                      <CircularProgress size={20} />
                    ) : (
                      <Chip
                        label={status}
                        color={status === 'OK' ? 'success' : 'error'}
                        variant="outlined"
                      />
                    )}
                  </TableCell>
                </TableRow>
                <TableRow>
                  <TableCell align="left">Salt</TableCell>
                  {/* Builds from Git have long versions, such as 3008.6+410.g284d6245d5. */}
                  <TableCell align="right" sx={{ overflowWrap: 'anywhere' }}>
                    {versions.isPending ? <CircularProgress size={20} /> : versions.data?.salt}
                  </TableCell>
                </TableRow>
                <TableRow>
                  <TableCell align="left">Ansible</TableCell>
                  <TableCell align="right">
                    {versions.isPending ? (
                      <CircularProgress size={20} />
                    ) : versions.data?.ansible ? (
                      versions.data.ansible
                    ) : (
                      <Tooltip title={versions.data?.ansible_problem ?? ''}>
                        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                          Unknown
                        </Typography>
                      </Tooltip>
                    )}
                  </TableCell>
                </TableRow>
                <TableRow>
                  <TableCell align="left">Agartha</TableCell>
                  <TableCell align="right">{Version}</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell align="left">Jobs</TableCell>
                  <TableCell align="right">
                    {isJIDLoading ? <CircularProgress size={20} /> : fShortenNumber(totalJIDCount)}
                  </TableCell>
                </TableRow>
                {fullAccess && <EventsRow />}
                <TableRow>
                  <TableCell align="left">Returns</TableCell>
                  <TableCell align="right">
                    {isReturnLoading ? (
                      <CircularProgress size={20} />
                    ) : (
                      fShortenNumber(totalReturnCount)
                    )}
                  </TableCell>
                </TableRow>
              </>
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </Card>
  );
};

export default StatusWidget;
