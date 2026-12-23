import React from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { isApiError } from 'src/api/client.ts';

interface DetailsPageProps {
  title: string;
  /** Labels and their values. */
  details: [string, React.ReactNode][];
  isLoading: boolean;
  error: unknown;
  /** Shown when the record doesn't exist. */
  missing: React.ReactNode;
  children?: React.ReactNode;
}

/** A page about one record: what identifies it, and then its data. */
const DetailsPage: React.FC<DetailsPageProps> = ({
  title,
  details,
  isLoading,
  error,
  missing,
  children,
}) => {
  const content = () => {
    if (isLoading) return <CircularProgress color="success" />;
    if (isApiError(error) && error.status === 404) return <Alert severity="info">{missing}</Alert>;
    if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
    return (
      <>
        <Box
          component="dl"
          sx={{
            m: 0,
            display: 'grid',
            gridTemplateColumns: { xs: '1fr', sm: 'max-content 1fr' },
            columnGap: 3,
            rowGap: { xs: 0, sm: 1 },
            alignItems: 'center',
          }}
        >
          {details.map(([label, value]) => (
            <React.Fragment key={label}>
              <Typography component="dt" variant="body2" sx={{ color: 'text.secondary' }}>
                {label}
              </Typography>
              <Box component="dd" sx={{ m: 0, mb: { xs: 1, sm: 0 }, overflowWrap: 'anywhere' }}>
                {value}
              </Box>
            </React.Fragment>
          ))}
        </Box>
        {children}
      </>
    );
  };

  return (
    <Stack spacing={2}>
      <Typography variant="h4" component="h1">
        {title}
      </Typography>
      {content()}
    </Stack>
  );
};

export default DetailsPage;
