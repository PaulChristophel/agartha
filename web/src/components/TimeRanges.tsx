import { sub, format, startOfDay } from 'date-fns';

import Box from '@mui/material/Box';
import Button from '@mui/material/Button';

const RANGES: [string, (now: Date) => Date][] = [
  ['Last hour', (now) => sub(now, { hours: 1 })],
  ['Today', startOfDay],
  ['Last 7 days', (now) => sub(now, { days: 7 })],
  ['Last 30 days', (now) => sub(now, { days: 30 })],
];

interface TimeRangesProps {
  /** Gets the start in local time, as an input for dates has it. */
  onSelect: (since: string) => void;
}

/** Buttons for common times, so that nobody has to enter dates for them. */
export default function TimeRanges({ onSelect }: TimeRangesProps) {
  return (
    <Box role="group" aria-label="Time range" sx={{ display: 'flex', flexWrap: 'wrap' }}>
      {RANGES.map(([label, start]) => (
        <Button
          key={label}
          size="small"
          color="inherit"
          onClick={() => onSelect(format(start(new Date()), "yyyy-MM-dd'T'HH:mm"))}
        >
          {label}
        </Button>
      ))}
    </Box>
  );
}
