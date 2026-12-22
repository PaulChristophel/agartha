import React from 'react';

import Grid from '@mui/material/Grid';
import Container from '@mui/material/Container';

import AccessNote from 'src/components/AccessNote.tsx';

import SyncCard from './SyncCard.tsx';
import KeysWidget from './KeysWidget.tsx';
import WaitingCard from './WaitingCard.tsx';
import DevicesCard from './DevicesCard.tsx';
import StatusWidget from './StatusWidget.tsx';
import FailuresCard from './FailuresCard.tsx';
import UpcomingCard from './UpcomingCard.tsx';
import ConformityWidget from './ConformityWidget.tsx';
import QuietMinionsCard from './QuietMinionsCard.tsx';

const SMALL = { xs: 12, sm: 6, md: 4, lg: 3 };
const WIDE = { xs: 12, md: 6, xl: 3 };

const AppView: React.FC = () => (
  <Container maxWidth="xl">
    <AccessNote of="jobs" />
    <Grid container spacing={3}>
      <Grid size={WIDE}>
        <WaitingCard />
      </Grid>
      <Grid size={WIDE}>
        <FailuresCard />
      </Grid>
      <Grid size={WIDE}>
        <UpcomingCard />
      </Grid>
      <Grid size={WIDE}>
        <QuietMinionsCard />
      </Grid>
      <Grid size={WIDE}>
        <DevicesCard />
      </Grid>
      <Grid size={WIDE}>
        <SyncCard />
      </Grid>
      <Grid size={SMALL}>
        <ConformityWidget />
      </Grid>
      <Grid size={SMALL}>
        <KeysWidget />
      </Grid>
      <Grid size={SMALL}>
        <StatusWidget />
      </Grid>
    </Grid>
  </Container>
);

export default AppView;
