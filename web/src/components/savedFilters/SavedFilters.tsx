import React, { useState } from 'react';
import { useSearchParams } from 'react-router-dom';

import Menu from '@mui/material/Menu';
import Button from '@mui/material/Button';
import Divider from '@mui/material/Divider';
import MenuItem from '@mui/material/MenuItem';
import ListItemText from '@mui/material/ListItemText';
import ArrowDropDownIcon from '@mui/icons-material/ArrowDropDown';

import {
  useSavedFilters,
  type FilterPage,
  type SavedFilter,
} from 'src/hooks/savedFilters/useSavedFilters.ts';

import { sharedWith } from './sharedWith.ts';
import SaveFilterDialog from './SaveFilterDialog.tsx';
import ManageFiltersDialog from './ManageFiltersDialog.tsx';
import { hasFilters, applyFilter, filterQuery } from './filterQuery.ts';

/** A menu that applies the saved filters of a page and saves the current ones. */
const SavedFilters: React.FC<{ page: FilterPage }> = ({ page }) => {
  const [params, setParams] = useSearchParams();
  const { data: filters = [], error } = useSavedFilters(page);
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [open, setOpen] = useState<'save' | 'manage' | SavedFilter | null>(null);
  const current = filterQuery(params);
  const applied = filters.find(({ query }) => filterQuery(new URLSearchParams(query)) === current);

  const choose = (action: () => void) => () => {
    setAnchor(null);
    action();
  };

  return (
    <>
      <Button
        size="small"
        aria-haspopup="menu"
        aria-expanded={anchor !== null}
        endIcon={<ArrowDropDownIcon />}
        onClick={(event) => setAnchor(event.currentTarget)}
        sx={{ textTransform: 'none' }}
      >
        {applied ? `Saved filter: ${applied.name}` : 'Saved filters'}
      </Button>
      <Menu anchorEl={anchor} open={anchor !== null} onClose={() => setAnchor(null)}>
        {error && <MenuItem disabled>Couldn’t load the saved filters</MenuItem>}
        {!error && filters.length === 0 && <MenuItem disabled>Nothing saved yet</MenuItem>}
        {filters.map((filter) => (
          <MenuItem
            key={filter.id}
            selected={filter === applied}
            onClick={choose(() => setParams((now) => applyFilter(filter.query, now)))}
          >
            <ListItemText primary={filter.name} secondary={sharedWith(filter)} />
          </MenuItem>
        ))}
        <Divider />
        <MenuItem disabled={!hasFilters(current)} onClick={choose(() => setOpen('save'))}>
          Save the current filters…
        </MenuItem>
        {filters.some(({ editable }) => editable) && (
          <MenuItem onClick={choose(() => setOpen('manage'))}>Edit or delete…</MenuItem>
        )}
      </Menu>
      {open === 'manage' && (
        <ManageFiltersDialog filters={filters} onEdit={setOpen} onClose={() => setOpen(null)} />
      )}
      {open !== null && open !== 'manage' && (
        <SaveFilterDialog
          page={page}
          params={params}
          filter={open === 'save' ? undefined : open}
          onClose={() => setOpen(open === 'save' ? null : 'manage')}
        />
      )}
    </>
  );
};

export default SavedFilters;
