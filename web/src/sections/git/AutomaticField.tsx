import React from 'react';

import Checkbox from '@mui/material/Checkbox';
import FormControlLabel from '@mui/material/FormControlLabel';

interface AutomaticFieldProps {
  /** Minutes between two looks, or 0 if the server doesn’t look on its own. */
  every: number;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

/** Chooses whether the server looks for new commits on its own. */
const AutomaticField: React.FC<AutomaticFieldProps> = ({ every, checked, onChange }) => (
  <FormControlLabel
    control={
      <Checkbox
        checked={checked && every > 0}
        disabled={every === 0}
        onChange={(event) => onChange(event.target.checked)}
      />
    }
    label={
      every > 0
        ? `Look for new commits every ${every} minutes`
        : 'Agartha is set up not to look for new commits on its own'
    }
  />
);

export default AutomaticField;
