import React from 'react';
import { Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import Card from '@mui/material/Card';
import Link from '@mui/material/Link';
import Table from '@mui/material/Table';
import Paper from '@mui/material/Paper';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import Typography from '@mui/material/Typography';
import CheckIcon from '@mui/icons-material/Check';
import { Theme, SxProps } from '@mui/material/styles';
import TableContainer from '@mui/material/TableContainer';
import DoDisturbIcon from '@mui/icons-material/DoDisturb';
import CircularProgress from '@mui/material/CircularProgress';
import PendingActionsIcon from '@mui/icons-material/PendingActions';
import ThumbDownOffAltIcon from '@mui/icons-material/ThumbDownOffAlt';

import useKeys from 'src/hooks/netapi/wheel/useKeys.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

interface KeysWidgetProps {
  sx?: SxProps<Theme>;
  [key: string]: unknown; // To allow other props
}

const KeysWidget: React.FC<KeysWidgetProps> = ({ sx, ...other }) => {
  const { minions, minionsDenied, minionsPre, minionsRejected, isLoading, error } = useKeys();
  const states = [
    { state: 'accepted', label: 'Accepted', icon: <CheckIcon />, keys: minions },
    { state: 'rejected', label: 'Rejected', icon: <DoDisturbIcon />, keys: minionsRejected },
    { state: 'denied', label: 'Denied', icon: <ThumbDownOffAltIcon />, keys: minionsDenied },
    { state: 'pending', label: 'Unaccepted', icon: <PendingActionsIcon />, keys: minionsPre },
  ];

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
      <Box>
        <Typography variant="h6" gutterBottom>
          Keys
        </Typography>
        <TableContainer component={Paper}>
          <Table size="small">
            <TableBody>
              {error ? (
                <TableRow>
                  <TableCell colSpan={2} align="center">
                    <Typography color="error">
                      Failed to load keys: {errorMessage(error)}
                    </Typography>
                  </TableCell>
                </TableRow>
              ) : (
                states.map(({ state, label, icon, keys }) => (
                  <TableRow key={state}>
                    <TableCell align="left">
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                        {icon}
                        <Link component={RouterLink} to={`/keys?state=${state}`} variant="body2">
                          {label}
                        </Link>
                      </Box>
                    </TableCell>
                    <TableCell align="right">
                      {isLoading ? <CircularProgress size={20} /> : keys.length}
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </TableContainer>
      </Box>
    </Card>
  );
};

export default KeysWidget;
