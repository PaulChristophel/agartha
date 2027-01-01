import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import FormControlLabel from '@mui/material/FormControlLabel';

import { type Difference, isAlwaysDifferent } from './differences.ts';

/** Pillar can hold thousands of values, which would make the page slow. */
const MAX_ROWS = 300;

interface DifferenceTableProps {
  /** What the rows are, such as "Grain". */
  label: string;
  rows: Difference[];
  minions: [string, string];
  /** Whether some of the values differ between all minions. */
  hasOwnValues?: boolean;
}

const Value: React.FC<{ value?: string }> = ({ value }) => (
  <TableCell sx={{ verticalAlign: 'top', overflowWrap: 'anywhere', whiteSpace: 'pre-wrap' }}>
    {value ?? (
      <Typography component="span" variant="body2" sx={{ color: 'text.disabled' }}>
        —
      </Typography>
    )}
  </TableCell>
);

/** Shows where two minions differ. */
const DifferenceTable: React.FC<DifferenceTableProps> = ({
  label,
  rows,
  minions,
  hasOwnValues = false,
}) => {
  const [search, setSearch] = useState('');
  const [showsSame, setShowsSame] = useState(false);
  const [showsOwn, setShowsOwn] = useState(false);
  const [showsAll, setShowsAll] = useState(false);

  const text = search.trim().toLowerCase();
  const wanted = rows.filter(
    (row) =>
      (showsSame || !row.same) &&
      (!text ||
        [row.path, row.left, row.right].some((value) => value?.toLowerCase().includes(text)))
  );
  const own = hasOwnValues ? wanted.filter((row) => !row.same && isAlwaysDifferent(row)) : [];
  const matching = showsOwn ? wanted : wanted.filter((row) => !own.includes(row));
  const shown = showsAll ? matching : matching.slice(0, MAX_ROWS);
  const different = rows.filter((row) => !row.same).length;

  return (
    <Box>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 2, mb: 1 }}>
        <TextField
          size="small"
          label="Search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        <FormControlLabel
          control={
            <Checkbox
              checked={showsSame}
              onChange={(event) => setShowsSame(event.target.checked)}
            />
          }
          label="Show what is the same too"
        />
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          {different.toLocaleString()} of {rows.length.toLocaleString()} differ
        </Typography>
      </Box>
      {own.length > 0 && (
        <Typography variant="body2" sx={{ color: 'text.secondary', mb: 1 }}>
          {own.length === 1 ? 'One is a name' : `${own.length} are names`}, addresses or numbers
          that every machine has its own of.{' '}
          <Button size="small" onClick={() => setShowsOwn(!showsOwn)}>
            {showsOwn ? 'Hide them' : 'Show them'}
          </Button>
        </Typography>
      )}
      {shown.length === 0 ? (
        <Typography>
          {text ? 'Nothing matches.' : different > 0 ? 'No other differences.' : 'No differences.'}
        </Typography>
      ) : (
        <TableContainer>
          <Table size="small" aria-label={`${label} differences`} sx={{ tableLayout: 'fixed' }}>
            <TableHead>
              <TableRow>
                <TableCell>{label}</TableCell>
                {minions.map((minion, index) => (
                  <TableCell key={index} sx={{ overflowWrap: 'anywhere' }}>
                    {minion}
                  </TableCell>
                ))}
              </TableRow>
            </TableHead>
            <TableBody>
              {shown.map((row) => (
                <TableRow key={row.path}>
                  <TableCell sx={{ verticalAlign: 'top', overflowWrap: 'anywhere' }}>
                    {row.path}
                    {row.note && (
                      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                        {row.note}
                      </Typography>
                    )}
                  </TableCell>
                  <Value value={row.left} />
                  <Value value={row.right} />
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      {matching.length > shown.length && (
        <Button onClick={() => setShowsAll(true)}>
          Show all {matching.length.toLocaleString()}
        </Button>
      )}
    </Box>
  );
};

export default DifferenceTable;
