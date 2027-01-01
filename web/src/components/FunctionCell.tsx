import Box from '@mui/material/Box';
import TableCell from '@mui/material/TableCell';

interface FunctionCellProps {
  fun: string;
  /** One line of text, which the server shortens. */
  args?: string;
}

/** What a job ran, with its arguments on at most two lines. */
export default function FunctionCell({ fun, args }: FunctionCellProps) {
  return (
    <TableCell sx={{ overflowWrap: 'anywhere', maxWidth: 420 }}>
      {fun}
      {args && (
        <Box
          title={args}
          sx={{
            color: 'text.secondary',
            fontFamily: 'monospace',
            fontSize: 12,
            display: '-webkit-box',
            WebkitLineClamp: 2,
            WebkitBoxOrient: 'vertical',
            overflow: 'hidden',
          }}
        >
          {args}
        </Box>
      )}
    </TableCell>
  );
}
