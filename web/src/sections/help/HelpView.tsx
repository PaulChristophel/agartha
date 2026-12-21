import { useEffect } from 'react';
import remarkGfm from 'remark-gfm';
import Markdown, { type Components } from 'react-markdown';
import { useParams, useLocation, Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import List from '@mui/material/List';
import Link from '@mui/material/Link';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableBody from '@mui/material/TableBody';
import Typography from '@mui/material/Typography';
import ListItemText from '@mui/material/ListItemText';
import ListItemButton from '@mui/material/ListItemButton';
import TableContainer from '@mui/material/TableContainer';

import { guides, anchorOf } from './guides.ts';

const components: Components = {
  h1: ({ children }) => (
    <Typography variant="h4" component="h1" sx={{ mb: 2 }}>
      {children}
    </Typography>
  ),
  h2: ({ children }) => (
    <Typography
      variant="h6"
      component="h2"
      id={anchorOf(String(children))}
      // Keeps the heading clear of the bar at the top.
      sx={{ mt: 4, mb: 1, scrollMarginTop: 96 }}
    >
      {children}
    </Typography>
  ),
  p: ({ children }) => <Typography sx={{ my: 1.5 }}>{children}</Typography>,
  li: ({ children }) => (
    <Typography component="li" sx={{ my: 0.75 }}>
      {children}
    </Typography>
  ),
  a: ({ href = '', children }) =>
    /^[/#]/.test(href) ? (
      <Link component={RouterLink} to={href}>
        {children}
      </Link>
    ) : (
      <Link href={href} target="_blank" rel="noopener noreferrer">
        {children}
      </Link>
    ),
  code: ({ children }) => (
    <Box
      component="code"
      sx={{ px: 0.5, borderRadius: 0.5, bgcolor: 'action.hover', overflowWrap: 'anywhere' }}
    >
      {children}
    </Box>
  ),
  table: ({ children }) => (
    <TableContainer sx={{ my: 2 }}>
      <Table size="small">{children}</Table>
    </TableContainer>
  ),
  thead: ({ children }) => <TableHead>{children}</TableHead>,
  tbody: ({ children }) => <TableBody>{children}</TableBody>,
  tr: ({ children }) => <TableRow>{children}</TableRow>,
  th: ({ children }) => <TableCell>{children}</TableCell>,
  td: ({ children }) => <TableCell sx={{ verticalAlign: 'top' }}>{children}</TableCell>,
};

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
