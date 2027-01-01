import React from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link as RouterLink } from 'react-router-dom';

import { Theme, SxProps } from '@mui/material/styles';
import {
  Card,
  Chip,
  Link,
  Table,
  Paper,
  Stack,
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

import { errorMessage } from 'src/utils/errorMessage.ts';
import { fShortenNumber } from 'src/utils/formatNumber.ts';

import { Version } from 'src/config.ts';
import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';
import { useChangelog } from 'src/api/changelog.ts';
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

interface CountRowProps {
  label: string;
  /** The page that lists them. */
  to: string;
  list: { isLoading: boolean; totalCount: number; error: unknown };
}

const CountRow: React.FC<CountRowProps> = ({
  label,
  to,
  list: { isLoading, totalCount, error },
}) => (
  <TableRow>
    <TableCell align="left">
      <Link component={RouterLink} to={to}>
        {label}
      </Link>
    </TableCell>
    <TableCell align="right">
      {isLoading ? (
        <CircularProgress size={20} />
      ) : error ? (
        <Tooltip title={errorMessage(error)}>
          <Typography variant="body2" color="error">
            Failed to load
          </Typography>
        </Tooltip>
      ) : (
        fShortenNumber(totalCount)
      )}
    </TableCell>
  </TableRow>
);

const EventsRow: React.FC = () => (
  <CountRow label="Events" to="/events" list={useEventPaginated(LATEST, 1, 1)} />
);

/** The running version links to the changelog, and tells when a newer release is out. */
const AgarthaRow: React.FC = () => {
  const { data } = useChangelog();
  const update = data?.update;
  return (
    <TableRow>
      <TableCell align="left">Agartha</TableCell>
      <TableCell align="right">
        <Stack
          direction="row"
          spacing={1}
          sx={{ justifyContent: 'flex-end', alignItems: 'center' }}
        >
          {update && (
            <Tooltip title={`See what changed in ${update.version}`}>
              <Chip
                component={RouterLink}
                to="/changelog#new"
                clickable
                size="small"
                color="warning"
                variant="outlined"
                label={`${update.version} available`}
              />
            </Tooltip>
          )}
          <Tooltip title="What changed in each release">
            <Link component={RouterLink} to="/changelog">
              {Version}
            </Link>
          </Tooltip>
        </Stack>
      </TableCell>
    </TableRow>
  );
};

const StatusWidget: React.FC<StatusWidgetProps> = ({ sx, ...other }) => {
  const versions = useVersions();
  const { status, isStatusLoading } = useStatus();

  const jobs = useJidPaginated(LATEST, 1, 1);
  const returns = useReturnPaginated(LATEST, 1, 1);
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
                    Failed to get the Salt version: {errorMessage(versions.error)}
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
                <AgarthaRow />
                <CountRow label="Jobs" to="/jobs" list={jobs} />
                {fullAccess && <EventsRow />}
                <CountRow label="Returns" to="/returns" list={returns} />
              </>
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </Card>
  );
};

export default StatusWidget;
