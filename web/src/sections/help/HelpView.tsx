import { useEffect } from 'react';
import remarkGfm from 'remark-gfm';
import Markdown from 'react-markdown';
import { useParams, useLocation, Link as RouterLink } from 'react-router-dom';

import List from '@mui/material/List';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import ListItemText from '@mui/material/ListItemText';
import ListItemButton from '@mui/material/ListItemButton';

import { guides } from './guides.ts';
import { components } from './markdown.tsx';

/** Shows the guides in src/help. */
export default function HelpView() {
  const { guide: id = guides[0].id } = useParams();
  const { hash, key } = useLocation();
  const guide = guides.find((candidate) => candidate.id === id);

  useEffect(() => {
    const heading = hash && document.getElementById(decodeURIComponent(hash.slice(1)));
    if (heading) heading.scrollIntoView();
    else window.scrollTo(0, 0);
    // The key changes when someone follows the same link again.
  }, [id, hash, key]);

  return (
    <Stack direction={{ xs: 'column', md: 'row' }} spacing={3} sx={{ alignItems: 'flex-start' }}>
      <List
        component="nav"
        aria-label="Guides"
        sx={{
          width: { xs: 1, md: 240 },
          flexShrink: 0,
          position: { md: 'sticky' },
          top: { md: 88 },
        }}
      >
        {guides.map(({ id: other, title, about }) => (
          <ListItemButton
            key={other}
            component={RouterLink}
            to={`/help/${other}`}
            selected={other === id}
            aria-current={other === id ? 'page' : undefined}
            sx={{ borderRadius: 1 }}
          >
            <ListItemText primary={title} secondary={about} />
          </ListItemButton>
        ))}
      </List>
      <Paper sx={{ p: 3, flexGrow: 1, minWidth: 0, maxWidth: 860, width: 1 }}>
        {guide ? (
          <Markdown remarkPlugins={[remarkGfm]} components={components}>
            {guide.text}
          </Markdown>
        ) : (
          <Alert severity="info">There is no such guide. Choose one from the list.</Alert>
        )}
      </Paper>
    </Stack>
  );
}
