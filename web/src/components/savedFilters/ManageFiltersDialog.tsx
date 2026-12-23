import React, { useState } from 'react';

import List from '@mui/material/List';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import ListItem from '@mui/material/ListItem';
import DialogTitle from '@mui/material/DialogTitle';
import ListItemText from '@mui/material/ListItemText';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import { useDeleteFilter, type SavedFilter } from 'src/hooks/savedFilters/useSavedFilters.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { sharedWith } from './sharedWith.ts';
import ConfirmDialog from '../ConfirmDialog.tsx';

interface ManageFiltersDialogProps {
  filters: SavedFilter[];
  onEdit: (filter: SavedFilter) => void;
  onClose: () => void;
}

const ManageFiltersDialog: React.FC<ManageFiltersDialogProps> = ({ filters, onEdit, onClose }) => {
  const [deleting, setDeleting] = useState<SavedFilter | null>(null);
  const remove = useDeleteFilter();

  if (deleting) {
    return (
      <ConfirmDialog
        title={`Delete “${deleting.name}”?`}
        action="Delete"
        color="error"
        disabled={remove.isPending}
        onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        onClose={() => {
          remove.reset();
          setDeleting(null);
        }}
      >
        {deleting.shared || deleting.teams.length > 0
          ? 'It is shared, so others lose it too.'
          : 'This only deletes the saved filter, not what it finds.'}
        {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
      </ConfirmDialog>
    );
  }

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Saved filters</DialogTitle>
      <DialogContent>
        {filters.length === 0 && 'There are none left.'}
        <List disablePadding>
          {filters.map((filter) => (
            <ListItem key={filter.id} disableGutters>
              <ListItemText
                primary={filter.name}
                secondary={sharedWith(filter)}
                sx={{ overflowWrap: 'anywhere' }}
              />
              {filter.editable && (
                <Button
                  size="small"
                  aria-label={`Edit ${filter.name}`}
                  onClick={() => onEdit(filter)}
                >
                  Edit
                </Button>
              )}
              {filter.manageable && (
                <Button
                  size="small"
                  color="error"
                  aria-label={`Delete ${filter.name}`}
                  onClick={() => setDeleting(filter)}
                >
                  Delete
                </Button>
              )}
            </ListItem>
          ))}
        </List>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
};

export default ManageFiltersDialog;
