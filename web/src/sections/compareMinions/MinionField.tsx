import React, { useState, useEffect } from 'react';

import TextField from '@mui/material/TextField';
import Autocomplete from '@mui/material/Autocomplete';

import useDebounce from 'src/hooks/useDebounce.ts';
import useMinionSearch from 'src/hooks/saltMinion/useMinionSearch.ts';

interface MinionFieldProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
}

/** Chooses a minion and suggests those that match what is typed. */
const MinionField: React.FC<MinionFieldProps> = ({ label, value, onChange }) => {
  const [typed, setTyped] = useState(value);
  const { minions, isLoading } = useMinionSearch(useDebounce(typed.trim(), 300));

  // The address can change by other means, such as the Back button.
  useEffect(() => setTyped(value), [value]);

  return (
    <Autocomplete
      freeSolo
      options={minions}
      // The server already searched for them.
      filterOptions={(options) => options}
      loading={isLoading}
      value={value}
      inputValue={typed}
      onInputChange={(_event, text) => setTyped(text)}
      onChange={(_event, chosen) => onChange(chosen?.trim() ?? '')}
      sx={{ flex: '1 1 260px' }}
      renderInput={(params) => <TextField {...params} label={label} />}
    />
  );
};

export default MinionField;
