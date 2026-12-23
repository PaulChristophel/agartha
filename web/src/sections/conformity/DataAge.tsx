import React, { useEffect, useReducer } from 'react';

import Alert from '@mui/material/Alert';
import Typography from '@mui/material/Typography';

import { fToNow, fDateTime } from 'src/utils/format-time.ts';

const MINUTE_MS = 60_000;
const OLD_MS = 24 * 60 * MINUTE_MS;

/** Tells when the conformity data was collected, and warns if that was over a day ago. */
const DataAge: React.FC<{ refreshedAt: string }> = ({ refreshedAt }) => {
  // Keeps the age right while the page stays open.
  const [, update] = useReducer((count: number) => count + 1, 0);
  useEffect(() => {
    const timer = setInterval(update, MINUTE_MS);
    return () => clearInterval(timer);
  }, []);

  const text = `Data as of ${fDateTime(refreshedAt)} (${fToNow(refreshedAt)})`;
  // eslint-disable-next-line react-hooks/purity
  if (Date.now() - Date.parse(refreshedAt) > OLD_MS) {
    return (
      <Alert severity="warning" sx={{ mb: 2 }}>
        {text}. Later highstates only show after a refresh.
      </Alert>
    );
  }
  return (
    <Typography variant="body2" sx={{ mb: 2, color: 'text.secondary' }}>
      {text}
    </Typography>
  );
};

export default DataAge;
