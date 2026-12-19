import React from 'react';

import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

interface ConfirmDialogProps {
  title: string;
  action: string;
  color?: 'primary' | 'error';
  disabled?: boolean;
  onConfirm: () => void;
  onClose: () => void;
  children: React.ReactNode;
}

const ConfirmDialog: React.FC<ConfirmDialogProps> = ({
  title,
  action,
  color = 'primary',
  disabled = false,
  onConfirm,
  onClose,
  children,
}) => (
  <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
    <DialogTitle>{title}</DialogTitle>
    <DialogContent>{children}</DialogContent>
    <DialogActions>
      <Button onClick={onClose}>Cancel</Button>
      <Button variant="contained" color={color} disabled={disabled} onClick={onConfirm}>
        {action}
      </Button>
    </DialogActions>
  </Dialog>
);

export default ConfirmDialog;
