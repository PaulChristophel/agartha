import React, { useState } from 'react';

import Button from '@mui/material/Button';

import ExportDialog from './ExportDialog.tsx';
import ImportDialog from './ImportDialog.tsx';

/** Moves saved jobs, playbooks and inventories between installations of Agartha. */
const TransferButtons: React.FC = () => {
  const [open, setOpen] = useState<'export' | 'import' | null>(null);
  return (
    <>
      <Button onClick={() => setOpen('import')}>Import file</Button>
      <Button onClick={() => setOpen('export')}>Export</Button>
      {open === 'export' && <ExportDialog onClose={() => setOpen(null)} />}
      {open === 'import' && <ImportDialog onClose={() => setOpen(null)} />}
    </>
  );
};

export default TransferButtons;
