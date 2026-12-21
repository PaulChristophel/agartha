import { Link, useParams } from 'react-router-dom';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import CircularProgress from '@mui/material/CircularProgress';

import useSaltEvent from 'src/hooks/saltEvent/useSaltEvent.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatPayload } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

const createTagLink = (tag: string) => {
  const jobRegex = /salt\/job\/(\d+)\/(ret|sub)\/([^/]+)/;
  const runRegex = /salt\/run\/(\d+)\/(ret|new)|(\d{20})/;
  let match = tag.match(jobRegex);

  if (match) {
    const jobId = match[1];
    const minionId = match[3];
    return <Link to={`/return/${jobId}/${minionId}/`}>{tag}</Link>;
  }

  match = tag.match(runRegex);
  if (match) {
    const jobId = match[1] || match[3];
    return <Link to={`/job/${jobId}`}>{tag}</Link>;
  }

  return tag;
};

export default function EventDetailsView() {
  const { id } = useParams<{ id: string }>();
  const numericId = id ? parseInt(id, 10) : null;
  const { alterTime, eventData, masterID, tag, isLoading, error } = useSaltEvent(numericId ?? 0);
  if (!id || numericId === null) {
    return <div>Error: ID parameter is missing or invalid</div>;
  }

  if (isLoading) {
    return <CircularProgress color="success" />;
  }

  if (error) {
    return <Alert severity="error">{errorMessage(error)}</Alert>;
  }

  return (
    <Box
      sx={{
        p: 2.5,
        border: 1,
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'background.neutral',
      }}
    >
      <h1>Event Details</h1>
      <p>ID: {id}</p>
      <p>Tag: {createTagLink(tag || '')}</p>
      <p>Master ID: {masterID}</p>
      <p>Start Time: {formatTime(alterTime)}</p>
      <div style={{ marginTop: '20px' }}>
        <h2>Data:</h2>
        <SaltOutput output={formatPayload(eventData)} data={eventData} />
      </div>
    </Box>
  );
}
