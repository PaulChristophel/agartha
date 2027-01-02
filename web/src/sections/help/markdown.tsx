import type { Components } from 'react-markdown';
import { Link as RouterLink } from 'react-router-dom';

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TableBody from '@mui/material/TableBody';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';

import { anchorOf } from './guides.ts';

/** How the guides and the changelog show their Markdown. */
export const components: Components = {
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
