import React from 'react';

import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Typography from '@mui/material/Typography';

import type { FilterPage } from 'src/hooks/savedFilters/useSavedFilters.ts';

import TimeRanges from './TimeRanges.tsx';
import SavedFilters from './savedFilters/SavedFilters.tsx';

interface ListNoteProps {
  /** What the list shows. */
  of: Exclude<FilterPage, 'conformity'>;
  /** The API leaves out rows older than a week unless the filters say otherwise. */
  onlyLastWeek: boolean;
  isFiltered: boolean;
  onClear: () => void;
  /** Shows the rows from a time on, up to now. */
  onSince: (since: string) => void;
  /** The controls that load the list again. */
  children?: React.ReactNode;
}

/** Says which rows a list leaves out, and offers to clear its filters. */
const ListNote: React.FC<ListNoteProps> = ({
  of,
  onlyLastWeek,
  isFiltered,
  onClear,
  onSince,
  children,
}) => (
  <Stack direction="row" sx={{ alignItems: 'center', flexWrap: 'wrap', gap: 1, minHeight: 32 }}>
    <TimeRanges onSelect={onSince} />
    <SavedFilters page={of} />
    {onlyLastWeek && (
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Showing the last 7 days. Set “From” to see older {of}.
      </Typography>
    )}
    {isFiltered && (
      <Button size="small" onClick={onClear}>
        Clear filters
      </Button>
    )}
    {children}
  </Stack>
);

export default ListNote;
