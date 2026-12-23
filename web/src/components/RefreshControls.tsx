import Box from '@mui/material/Box';
import Switch from '@mui/material/Switch';
import Tooltip from '@mui/material/Tooltip';
import IconButton from '@mui/material/IconButton';
import Typography from '@mui/material/Typography';
import RefreshIcon from '@mui/icons-material/Refresh';
import FormControlLabel from '@mui/material/FormControlLabel';

interface RefreshControlsProps {
  /** When the rows arrived, or 0 before that. */
  updatedAt: number;
  isRefreshing: boolean;
  onRefresh: () => void;
  isAuto: boolean;
  onAuto: (isAuto: boolean) => void;
}

/** Loads a list again, once or every 10 seconds. */
export default function RefreshControls({
  updatedAt,
  isRefreshing,
  onRefresh,
  isAuto,
  onAuto,
}: RefreshControlsProps) {
  return (
    <Box sx={{ display: 'flex', alignItems: 'center', ml: 'auto', gap: 1 }}>
      {updatedAt > 0 && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          Updated {new Date(updatedAt).toLocaleTimeString()}
        </Typography>
      )}
      <Tooltip title="Refresh">
        {/* A disabled button has no events for the tooltip. */}
        <span>
          <IconButton
            size="small"
            aria-label="Refresh"
            // It would flicker while the list refreshes by itself.
            disabled={isRefreshing && !isAuto}
            onClick={onRefresh}
          >
            <RefreshIcon fontSize="small" />
          </IconButton>
        </span>
      </Tooltip>
      <FormControlLabel
        sx={{ mr: 0 }}
        control={
          <Switch
            size="small"
            checked={isAuto}
            onChange={(event) => onAuto(event.target.checked)}
          />
        }
        label="Every 10 seconds"
        slotProps={{ typography: { variant: 'body2' } }}
      />
    </Box>
  );
}
