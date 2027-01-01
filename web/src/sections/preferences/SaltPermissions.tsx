import React from 'react';
import { useQuery } from '@tanstack/react-query';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { apiClient } from 'src/api/client.ts';
import { useSession } from 'src/api/session.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import HelpLink from 'src/components/HelpLink.tsx';

import SaltRules from '../teams/SaltRules.tsx';

/** Shows what Salt lets the user run, as of the last sign-in. */
const SaltPermissions: React.FC = () => {
  const id = useSession().authUser?.id;
  const { data, error } = useQuery({
    queryKey: queryKeys.saltAccess.permissions(id),
    queryFn: async ({ signal }) => {
      const response = await apiClient.get<{ salt_permissions: string }>(
        `/api/v1/secure/user_settings/${id}`,
        { signal }
      );
      // The answer has more than this page needs, so only the permissions are kept.
      return { rules: JSON.parse(response.data.salt_permissions) as unknown };
    },
    enabled: id !== undefined,
  });

  return (
    <Stack spacing={1}>
      <Typography variant="h6">What I can run</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        These are your Salt permissions from all your groups together, as of your last sign-in.
        Functions are patterns: “.*” stands for all of them.{' '}
        <HelpLink to="permissions#ask-for-access">Ask for access</HelpLink>
      </Typography>
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {!data && !error && <CircularProgress color="success" />}
      {data && (
        <Box sx={{ maxHeight: 400, overflowY: 'auto' }}>
          <SaltRules rules={data.rules} />
        </Box>
      )}
    </Stack>
  );
};

export default SaltPermissions;
