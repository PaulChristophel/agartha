import React, { useState } from 'react';

import Grid from '@mui/material/Grid';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Container from '@mui/material/Container';
import Typography from '@mui/material/Typography';

import { useSession } from 'src/api/session.ts';
import { usePreferences } from 'src/api/preferences.ts';

import AccessNote from 'src/components/AccessNote.tsx';

import { arrange } from './cards.ts';
import { CARDS } from './registry.tsx';
import ArrangeDialog from './ArrangeDialog.tsx';

const AppView: React.FC = () => {
  const superuser = useSession().authUser?.is_superuser ?? false;
  const { dashboard } = usePreferences();
  const [arranging, setArranging] = useState(false);
  const cards = CARDS.filter((card) => superuser || !card.superuserOnly);
  const shown = arrange(
    cards.map((card) => card.id),
    dashboard
  ).filter((row) => row.shown);
  return (
    <Container maxWidth="xl">
      <AccessNote of="jobs" />
      <Stack direction="row" sx={{ justifyContent: 'flex-end', mb: 2 }}>
        <Button size="small" onClick={() => setArranging(true)}>
          Arrange
        </Button>
      </Stack>
      {shown.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          Every card is hidden. Choose Arrange to show some.
        </Typography>
      )}
      <Grid container spacing={3}>
        {shown.map(({ id }) => {
          const card = cards.find((other) => other.id === id)!;
          return (
            <Grid key={id} size={card.size}>
              {card.element}
            </Grid>
          );
        })}
      </Grid>
      <ArrangeDialog
        open={arranging}
        onClose={() => setArranging(false)}
        cards={cards.map(({ id, title }) => ({ id, title }))}
      />
    </Container>
  );
};

export default AppView;
