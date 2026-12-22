import React, { useState, useEffect } from 'react';

import { Theme, SxProps } from '@mui/material/styles';
import {
  Card,
  Chip,
  Table,
  Paper,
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
import { useSession } from 'src/api/session.ts';
import { isFullAccess, useSaltAccess } from 'src/api/saltAccess.ts';

import useStatus from './useStatus.ts';
import saltVersion from './saltVersion.ts';

interface StatusWidgetProps {
  sx?: SxProps<Theme>;
  [key: string]: unknown; // To allow other props
}

const LATEST = {};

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
  const [saltVersionData, setSaltVersionData] = useState<string | null>(null);
  const [isSaltVersionLoading, setIsSaltVersionLoading] = useState<boolean>(true);
  const [saltVersionError, setSaltVersionError] = useState<string | null>(null);
  const { status: sessionStatus } = useSession();

  const { status, isStatusLoading } = useStatus();

  const queryParams = React.useMemo(() => ({}), []);

  const { isLoading: isJIDLoading, totalCount: totalJIDCount } = useJidPaginated(queryParams, 1, 1);
  const { isLoading: isReturnLoading, totalCount: totalReturnCount } = useReturnPaginated(
    queryParams,
    1,
    1
  );
  const fullAccess = isFullAccess(useSaltAccess());

  useEffect(() => {
    const fetchSaltVersion = async () => {
      setIsSaltVersionLoading(true);
      try {
        const output = await saltVersion();
        setSaltVersionData(output);
      } catch (error) {
        console.error(`Failed to get salt version: `, error);
        setSaltVersionError(`Failed to get salt version: ${error}`);
      } finally {
        setIsSaltVersionLoading(false);
      }
    };

    if (sessionStatus === 'authenticated') {
      setSaltVersionError(null);
      void fetchSaltVersion();
    } else if (sessionStatus === 'anonymous') {
      setSaltVersionError('Signed out');
      setIsSaltVersionLoading(false);
    }
  }, [sessionStatus]);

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
            {saltVersionError ? (
              <TableRow>
                <TableCell colSpan={2} align="center">
                  <Typography color="error">Error: {saltVersionError}</Typography>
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
                  <TableCell align="right">
                    {isSaltVersionLoading ? <CircularProgress size={20} /> : saltVersionData}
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
