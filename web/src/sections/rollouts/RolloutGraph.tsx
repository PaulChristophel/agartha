import React, { useId } from 'react';

import Box from '@mui/material/Box';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';
import { useTheme, type Theme } from '@mui/material/styles';

import type { RunStepState } from 'src/hooks/runs/useRuns.ts';
import type { StepAfter } from 'src/hooks/savedJobs/useSavedJobs.ts';

import { layOut, branches, type Edge } from './graph.ts';

const WIDTH = 168;
const HEIGHT = 44;
const GAP = { x: 56, y: 20 };
const MARGIN = 4;
const MAX_LETTERS = 20;

interface GraphStep {
  name: string;
  after?: StepAfter[] | null;
  state?: RunStepState;
}

const LINES = [
  { when: 'success', label: 'if it succeeds', dash: undefined },
  { when: 'failure', label: 'if it fails', dash: '6 3' },
  { when: 'always', label: 'in any case', dash: '2 3' },
] as const;

const lineColor = (when: StepAfter['when'], { palette }: Theme) =>
  ({
    success: palette.success.main,
    failure: palette.error.main,
    always: palette.text.secondary,
  })[when];

function stepColor(state: RunStepState | undefined, { palette }: Theme): string {
  switch (state) {
    case 'succeeded':
      return palette.success.main;
    case 'failed':
      return palette.error.main;
    case 'approval':
      return palette.warning.main;
    case 'starting':
    case 'running':
      return palette.info.main;
    default:
      return palette.text.disabled;
  }
}

const left = (column: number) => MARGIN + column * (WIDTH + GAP.x);
const middle = (row: number) => MARGIN + row * (HEIGHT + GAP.y) + HEIGHT / 2;

function lineOf({ path }: Edge): string {
  const parts = [`M ${left(path[0].column) + WIDTH} ${middle(path[0].row)}`];
  path.slice(1).forEach(({ column, row }, index) => {
    const x = left(column);
    const before = middle(path[index].row);
    const bend = x - GAP.x / 2;
    // The arrow needs a little space before the step.
    const last = index === path.length - 2;
    parts.push(`C ${bend} ${before} ${bend} ${middle(row)} ${last ? x - 2 : x} ${middle(row)}`);
    if (!last) parts.push(`H ${x + WIDTH}`);
  });
  return parts.join(' ');
}

const shorten = (text: string) =>
  text.length > MAX_LETTERS ? `${text.slice(0, MAX_LETTERS - 1)}…` : text;

/** Draws which step follows which. Shows nothing if they just follow one another. */
const RolloutGraph: React.FC<{ steps: GraphStep[] }> = ({ steps }) => {
  const theme = useTheme();
  const id = useId();
  if (!branches(steps)) return null;
  const { cells, edges, columns, rows } = layOut(steps);
  const width = 2 * MARGIN + columns * (WIDTH + GAP.x) - GAP.x;
  const height = 2 * MARGIN + rows * (HEIGHT + GAP.y) - GAP.y;
  return (
    <Box>
      <Box sx={{ overflowX: 'auto' }}>
        <svg width={width} height={height} role="img" aria-label="The order of the steps">
          <defs>
            {LINES.map(({ when }) => (
              <marker
                key={when}
                id={`${id}${when}`}
                viewBox="0 0 8 8"
                refX="7"
                refY="4"
                markerWidth="7"
                markerHeight="7"
                orient="auto"
              >
                <path d="M 0 0 L 8 4 L 0 8 z" fill={lineColor(when, theme)} />
              </marker>
            ))}
          </defs>
          {edges.map((edge) => (
            <path
              key={`${edge.from} ${edge.to}`}
              d={lineOf(edge)}
              fill="none"
              stroke={lineColor(edge.when, theme)}
              strokeWidth={1.5}
              strokeDasharray={LINES.find(({ when }) => when === edge.when)?.dash}
              markerEnd={`url(#${id}${edge.when})`}
            />
          ))}
          {steps.map(({ name, state }, index) => (
            <g
              // Steps have no identity of their own, only a place.

              key={index}
              transform={`translate(${left(cells[index].column)} ${middle(cells[index].row) - HEIGHT / 2})`}
              opacity={state === 'skipped' ? 0.5 : 1}
            >
              <title>{`${index + 1}. ${name}`}</title>
              <rect
                width={WIDTH}
                height={HEIGHT}
                rx={8}
                fill={theme.palette.background.paper}
                stroke={stepColor(state, theme)}
                strokeWidth={state && state !== 'waiting' && state !== 'skipped' ? 2 : 1}
              />
              <text
                x={12}
                y={HEIGHT / 2}
                dominantBaseline="central"
                fontSize={13}
                fill={theme.palette.text.primary}
              >
                {shorten(`${index + 1}. ${name}`)}
              </text>
            </g>
          ))}
        </svg>
      </Box>
      <Stack direction="row" useFlexGap sx={{ columnGap: 2, flexWrap: 'wrap', mt: 0.5 }}>
        {LINES.filter(({ when }) => edges.some((edge) => edge.when === when)).map(
          ({ when, label, dash }) => (
            <Stack key={when} direction="row" spacing={0.75} sx={{ alignItems: 'center' }}>
              <svg width={24} height={4} aria-hidden>
                <path
                  d="M 0 2 H 24"
                  stroke={lineColor(when, theme)}
                  strokeWidth={2}
                  strokeDasharray={dash}
                />
              </svg>
              <Typography variant="caption" sx={{ color: 'text.secondary' }}>
                {label}
              </Typography>
            </Stack>
          )
        )}
      </Stack>
    </Box>
  );
};

export default RolloutGraph;
