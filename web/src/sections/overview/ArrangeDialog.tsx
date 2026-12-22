import React, { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';

import List from '@mui/material/List';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import ListItem from '@mui/material/ListItem';
import IconButton from '@mui/material/IconButton';
import DialogTitle from '@mui/material/DialogTitle';
import ListItemText from '@mui/material/ListItemText';
import ListItemIcon from '@mui/material/ListItemIcon';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import KeyboardArrowUpIcon from '@mui/icons-material/KeyboardArrowUp';
import KeyboardArrowDownIcon from '@mui/icons-material/KeyboardArrowDown';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import { usePreferences, savePreferences, type DashboardLayout } from 'src/api/preferences.ts';

import { arrange } from './cards.ts';

interface ArrangeDialogProps {
  open: boolean;
  onClose: () => void;
  /** The cards the user may see, in their usual order. */
  cards: { id: string; title: string }[];
}

/** Chooses which cards the dashboard shows, and in what order. */
const ArrangeDialog: React.FC<ArrangeDialogProps> = ({ open, onClose, cards }) => (
  <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
    {/* Mounted only while open, so that it starts from what is saved. */}
    {open && <Arrangement cards={cards} onClose={onClose} />}
  </Dialog>
);

const Arrangement: React.FC<Omit<ArrangeDialogProps, 'open'>> = ({ cards, onClose }) => {
  const queryClient = useQueryClient();
  const preferences = usePreferences();
  const ids = cards.map((card) => card.id);
  const [rows, setRows] = useState(() => arrange(ids, preferences.dashboard));
  const title = (id: string) => cards.find((card) => card.id === id)?.title ?? id;
  const save = useMutation({
    mutationFn: async (dashboard: DashboardLayout) => {
      await queryClient.cancelQueries({ queryKey: queryKeys.preferences.all() });
      // Cards that the user can't see now, such as those for superusers, keep their place.
      const unseen = (list: string[]) => list.filter((id) => !ids.includes(id));
      return savePreferences({
        ...preferences,
        dashboard: {
          order: [...dashboard.order, ...unseen(preferences.dashboard.order)],
          hidden: [...dashboard.hidden, ...unseen(preferences.dashboard.hidden)],
        },
      });
    },
    onSuccess: (data) => {
      queryClient.setQueryData(queryKeys.preferences.all(), data);
      onClose();
    },
  });
  const move = (from: number, to: number) =>
    setRows((current) => {
      const next = [...current];
      const [row] = next.splice(from, 1);
      next.splice(to, 0, row);
      return next;
    });

  return (
    <>
      <DialogTitle>Arrange the dashboard</DialogTitle>
      <DialogContent dividers sx={{ p: 0 }}>
        <List dense>
          {rows.map((row, index) => (
            <ListItem
              key={row.id}
              secondaryAction={
                <>
                  <IconButton
                    size="small"
                    aria-label={`Move ${title(row.id)} up`}
                    disabled={index === 0}
                    onClick={() => move(index, index - 1)}
                  >
                    <KeyboardArrowUpIcon fontSize="small" />
                  </IconButton>
                  <IconButton
                    size="small"
                    aria-label={`Move ${title(row.id)} down`}
                    disabled={index === rows.length - 1}
                    onClick={() => move(index, index + 1)}
                  >
                    <KeyboardArrowDownIcon fontSize="small" />
                  </IconButton>
                </>
              }
            >
              <ListItemIcon sx={{ minWidth: 36 }}>
                <Checkbox
                  edge="start"
                  size="small"
                  checked={row.shown}
                  slotProps={{ input: { 'aria-label': `Show ${title(row.id)}` } }}
                  onChange={(event) =>
                    setRows((current) =>
                      current.map((other) =>
                        other.id === row.id ? { ...other, shown: event.target.checked } : other
                      )
                    )
                  }
                />
              </ListItemIcon>
              <ListItemText primary={title(row.id)} />
            </ListItem>
          ))}
        </List>
        {save.error && (
          <Alert severity="error" sx={{ m: 2 }}>
            {errorMessage(save.error)}
          </Alert>
        )}
      </DialogContent>
      <DialogActions>
        <Button
          sx={{ mr: 'auto' }}
          onClick={() => setRows(arrange(ids, { order: [], hidden: [] }))}
          disabled={save.isPending}
        >
          Usual order
        </Button>
        <Button onClick={onClose}>Cancel</Button>
        <Button
          variant="contained"
          disabled={save.isPending}
          onClick={() =>
            save.mutate({
              order: rows.map((row) => row.id),
              hidden: rows.filter((row) => !row.shown).map((row) => row.id),
            })
          }
        >
          Save
        </Button>
      </DialogActions>
    </>
  );
};

export default ArrangeDialog;
