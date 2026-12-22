import React from 'react';
import { Link as RouterLink } from 'react-router-dom';

import Link from '@mui/material/Link';
import List from '@mui/material/List';
import ListItem from '@mui/material/ListItem';
import Typography from '@mui/material/Typography';

export interface CardItem {
  key: string | number;
  label: string;
  to?: string;
  detail?: React.ReactNode;
  /** Colors the detail, such as for a failure. */
  tone?: 'error' | 'warning';
}

/** The rows of a dashboard card: a name that links to its page, and a line about it. */
const CardList: React.FC<{ items: CardItem[]; more?: React.ReactNode }> = ({ items, more }) => (
  <List dense disablePadding>
    {items.map(({ key, label, to, detail, tone }) => (
      <ListItem
        key={key}
        disableGutters
        sx={{ display: 'block', py: 0.75, borderBottom: 1, borderColor: 'divider' }}
      >
        <Typography variant="body2" sx={{ overflowWrap: 'anywhere' }}>
          {to ? (
            <Link component={RouterLink} to={to}>
              {label}
            </Link>
          ) : (
            label
          )}
        </Typography>
        {detail && (
          <Typography
            variant="caption"
            component="div"
            sx={{ color: tone ? `${tone}.main` : 'text.secondary' }}
          >
            {detail}
          </Typography>
        )}
      </ListItem>
    ))}
    {more && (
      <ListItem disableGutters sx={{ pt: 0.75 }}>
        <Typography variant="caption" sx={{ color: 'text.secondary' }}>
          {more}
        </Typography>
      </ListItem>
    )}
  </List>
);

export default CardList;
