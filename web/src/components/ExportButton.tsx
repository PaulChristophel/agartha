import { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';

import { toCsv } from 'src/utils/csv.ts';
import { downloadBlob } from 'src/utils/downloadBlob.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

interface ExportButtonProps {
  /** Such as "jobs". */
  of: string;
  /** How many rows the list has. */
  count: number;
  /** Loads the headings and the rows. */
  load: () => Promise<unknown[][]>;
}

/** Saves all rows of a list, not only the page that is open, as a CSV file. */
export default function ExportButton({ of, count, load }: ExportButtonProps) {
  const [isExporting, setIsExporting] = useState(false);
  const [notice, setNotice] = useState<{ severity: 'error' | 'info'; text: string } | null>(null);

  const save = async () => {
    setIsExporting(true);
    setNotice(null);
    try {
      const rows = await load();
      downloadBlob(new Blob([toCsv(rows)], { type: 'text/csv;charset=utf-8' }), `${of}.csv`);
      const saved = rows.length - 1;
      if (saved < count) {
        setNotice({
          severity: 'info',
          text: `The file has the first ${saved.toLocaleString()} of ${count.toLocaleString()} ${of}. Use the filters to get the others.`,
        });
      }
    } catch (failure) {
      setNotice({
        severity: 'error',
        text: `Couldn’t export the ${of}: ${errorMessage(failure)}`,
      });
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <Box sx={{ mb: 2 }}>
      <Button variant="contained" disabled={isExporting || count === 0} onClick={() => void save()}>
        {isExporting ? 'Exporting...' : 'Export to CSV'}
      </Button>
      {notice && (
        <Alert severity={notice.severity} sx={{ mt: 2 }} onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
    </Box>
  );
}
