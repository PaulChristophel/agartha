import { useState } from 'react';

import Menu from '@mui/material/Menu';
import Button from '@mui/material/Button';
import Divider from '@mui/material/Divider';
import MenuItem from '@mui/material/MenuItem';
import HistoryIcon from '@mui/icons-material/History';

import { forgetCommands, recentCommands, type RecentCommand } from './recentCommands.ts';

/** Lets the user pick a command that they ran before. Picking one doesn't run it. */
export default function RecentCommands({ onPick }: { onPick: (command: RecentCommand) => void }) {
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [commands, setCommands] = useState<RecentCommand[]>([]);
  const close = () => setAnchor(null);
  return (
    <>
      <Button
        color="inherit"
        startIcon={<HistoryIcon />}
        aria-haspopup="menu"
        onClick={(event) => {
          setCommands(recentCommands().reverse());
          setAnchor(event.currentTarget);
        }}
      >
        Recent commands
      </Button>
      <Menu
        anchorEl={anchor}
        open={anchor !== null}
        onClose={close}
        slotProps={{ paper: { sx: { maxWidth: 720, maxHeight: 420 } } }}
      >
        {commands.length === 0 && (
          <MenuItem disabled>Commands that you run in this browser tab show up here.</MenuItem>
        )}
        {commands.map((command) => (
          <MenuItem
            key={command.line}
            title={command.line}
            onClick={() => {
              close();
              onPick(command);
            }}
            sx={{ fontFamily: 'monospace', fontSize: 13 }}
          >
            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{command.line}</span>
          </MenuItem>
        ))}
        {commands.length > 0 && <Divider />}
        {commands.length > 0 && (
          <MenuItem
            onClick={() => {
              forgetCommands();
              close();
            }}
          >
            Clear recent commands
          </MenuItem>
        )}
      </Menu>
    </>
  );
}
