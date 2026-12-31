import React, { useId, useRef, useState } from 'react';

import Box from '@mui/material/Box';
import Menu from '@mui/material/Menu';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import MenuItem from '@mui/material/MenuItem';
import Typography from '@mui/material/Typography';
import ListSubheader from '@mui/material/ListSubheader';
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
  /** Whether something is missing, while it is edited. */
  incomplete?: boolean;
}

/** Lets the graph change the steps. Steps are named by their numbers, from 0. */
export interface GraphEditing {
  selected: number | null;
  onSelect: (step: number) => void;
  /** Adds a step that waits for a result of another one. */
  onAdd: (after: number, when: StepAfter['when']) => void;
  /** Lets a step wait for a result of another one. Returns why it can't, if it can't. */
  onConnect: (from: number, to: number, when: StepAfter['when']) => string | null;
  /** Changes what a step waits for, or removes it with null. */
  onCondition: (from: number, to: number, when: StepAfter['when'] | null) => void;
  /** Whether more steps may be added. */
  canAdd: boolean;
}

type Opened =
  | { kind: 'add'; step: number; anchor: Element }
  | { kind: 'edge'; from: number; to: number; x: number; y: number }
  | null;

/** A click that moved less than this is no drag. */
const DRAG = 5;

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
    case 'queued':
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
const RolloutGraph: React.FC<{ steps: GraphStep[]; editing?: GraphEditing }> = ({
  steps,
  editing,
}) => {
  const theme = useTheme();
  const id = useId();
  const svg = useRef<SVGSVGElement>(null);
  const [drag, setDrag] = useState<{
    from: number;
    x: number;
    y: number;
    moved: boolean;
    handle: Element;
  } | null>(null);
  const [opened, setOpened] = useState<Opened>(null);
  const [problem, setProblem] = useState('');
  if (!editing && !branches(steps)) return null;
  const { cells, edges, columns, rows } = layOut(steps);
  // Room for the handles on the right.
  const width = 2 * MARGIN + columns * (WIDTH + GAP.x) - GAP.x + (editing ? 12 : 0);
  const height = 2 * MARGIN + rows * (HEIGHT + GAP.y) - GAP.y;
  const top = (index: number) => middle(cells[index].row) - HEIGHT / 2;
  const point = (event: React.PointerEvent) => {
    const box = svg.current!.getBoundingClientRect();
    return { x: event.clientX - box.left, y: event.clientY - box.top };
  };
  const stepAt = (x: number, y: number) =>
    steps.findIndex(
      (_, index) =>
        x >= left(cells[index].column) &&
        x <= left(cells[index].column) + WIDTH &&
        y >= top(index) &&
        y <= top(index) + HEIGHT
    );
  const activate = (action: (element: SVGElement) => void) => ({
    onKeyDown: (event: React.KeyboardEvent<SVGElement>) => {
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        action(event.currentTarget);
      }
    },
  });
  const handleX = (index: number) => left(cells[index].column) + WIDTH;
  return (
    <Box>
      {problem && (
        <Alert severity="warning" onClose={() => setProblem('')} sx={{ mb: 1 }}>
          {problem}
        </Alert>
      )}
      <Box
        sx={{
          overflowX: 'auto',
          '& [role=button]:focus': { outline: 'none' },
          '& [role=button]:focus-visible': {
            outline: (theme) => `2px solid ${theme.palette.primary.main}`,
          },
        }}
      >
        <svg
          ref={svg}
          width={width}
          height={height}
          role={editing ? 'group' : 'img'}
          aria-label="The order of the steps"
          style={{ touchAction: drag ? 'none' : undefined, userSelect: 'none' }}
          onPointerMove={(event) => {
            if (!drag) return;
            const { x, y } = point(event);
            const far = Math.hypot(x - handleX(drag.from), y - middle(cells[drag.from].row)) > DRAG;
            setDrag({ ...drag, x, y, moved: drag.moved || far });
          }}
          onPointerUp={(event) => {
            if (!drag || !editing) return;
            setDrag(null);
            if (!drag.moved) {
              setOpened({ kind: 'add', step: drag.from, anchor: drag.handle });
              return;
            }
            const { x, y } = point(event);
            const to = stepAt(x, y);
            if (to < 0 || to === drag.from) return;
            setProblem(editing.onConnect(drag.from, to, 'success') ?? '');
          }}
          onPointerLeave={() => setDrag(null)}
        >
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
            <g key={`${edge.from} ${edge.to}`}>
              <path
                d={lineOf(edge)}
                fill="none"
                stroke={lineColor(edge.when, theme)}
                strokeWidth={1.5}
                strokeDasharray={LINES.find(({ when }) => when === edge.when)?.dash}
                markerEnd={`url(#${id}${edge.when})`}
              />
              {editing && (
                <path
                  d={lineOf(edge)}
                  fill="none"
                  stroke="transparent"
                  strokeWidth={12}
                  role="button"
                  tabIndex={0}
                  aria-label={`Step ${edge.from + 1} to step ${edge.to + 1}, ${LINES.find(({ when }) => when === edge.when)?.label}`}
                  style={{ cursor: 'pointer' }}
                  onClick={(event) =>
                    setOpened({
                      kind: 'edge',
                      from: edge.from,
                      to: edge.to,
                      x: event.clientX,
                      y: event.clientY,
                    })
                  }
                  {...activate((element) => {
                    const box = element.ownerSVGElement!.getBoundingClientRect();
                    const cell = cells[edge.to];
                    setOpened({
                      kind: 'edge',
                      from: edge.from,
                      to: edge.to,
                      x: box.left + left(cell.column) - GAP.x / 2,
                      y: box.top + middle(cell.row),
                    });
                  })}
                />
              )}
            </g>
          ))}
          {drag?.moved && (
            <path
              d={`M ${handleX(drag.from)} ${middle(cells[drag.from].row)} L ${drag.x} ${drag.y}`}
              stroke={theme.palette.primary.main}
              strokeWidth={1.5}
              strokeDasharray="4 3"
              fill="none"
              pointerEvents="none"
            />
          )}
          {steps.map(({ name, state, incomplete }, index) => (
            <g
              // Steps have no identity of their own, only a place.

              key={index}
              transform={`translate(${left(cells[index].column)} ${middle(cells[index].row) - HEIGHT / 2})`}
              opacity={state === 'skipped' ? 0.5 : 1}
            >
              {editing && (
                <rect
                  width={WIDTH}
                  height={HEIGHT}
                  rx={8}
                  fill="transparent"
                  role="button"
                  tabIndex={0}
                  aria-label={`Step ${index + 1}: ${name}${incomplete ? ', incomplete' : ''}`}
                  aria-pressed={editing.selected === index}
                  style={{ cursor: 'pointer' }}
                  onClick={() => editing.onSelect(index)}
                  {...activate(() => editing.onSelect(index))}
                />
              )}
              <title>{`${index + 1}. ${name}`}</title>
              <rect
                width={WIDTH}
                height={HEIGHT}
                rx={8}
                fill={theme.palette.background.paper}
                stroke={
                  editing?.selected === index
                    ? theme.palette.primary.main
                    : incomplete
                      ? theme.palette.error.main
                      : stepColor(state, theme)
                }
                strokeWidth={
                  editing?.selected === index ||
                  (state && state !== 'waiting' && state !== 'skipped')
                    ? 2
                    : 1
                }
                pointerEvents="none"
              />
              <text
                x={12}
                y={HEIGHT / 2}
                dominantBaseline="central"
                fontSize={13}
                fill={theme.palette.text.primary}
                pointerEvents="none"
              >
                {shorten(`${index + 1}. ${name}`)}
              </text>
              {editing && (
                <g
                  transform={`translate(${WIDTH} ${HEIGHT / 2})`}
                  role="button"
                  tabIndex={0}
                  aria-label={`Add or connect after step ${index + 1}`}
                  style={{ cursor: 'crosshair' }}
                  onPointerDown={(event) => {
                    event.preventDefault();
                    (event.currentTarget.ownerSVGElement ?? svg.current)?.setPointerCapture?.(
                      event.pointerId
                    );
                    setDrag({
                      from: index,
                      ...point(event),
                      moved: false,
                      handle: event.currentTarget,
                    });
                  }}
                  {...activate((anchor) => setOpened({ kind: 'add', step: index, anchor }))}
                >
                  <circle
                    r={8}
                    fill={theme.palette.background.paper}
                    stroke={theme.palette.primary.main}
                    strokeWidth={1.5}
                  />
                  <path
                    d="M -4 0 H 4 M 0 -4 V 4"
                    stroke={theme.palette.primary.main}
                    strokeWidth={1.5}
                    pointerEvents="none"
                  />
                </g>
              )}
            </g>
          ))}
        </svg>
      </Box>
      {editing && (
        <>
          <Menu
            open={opened?.kind === 'add'}
            anchorEl={opened?.kind === 'add' ? opened.anchor : null}
            disableRestoreFocus
            onClose={() => setOpened(null)}
          >
            <ListSubheader>
              {opened?.kind === 'add' && `New step after step ${opened.step + 1}`}
            </ListSubheader>
            {LINES.map(({ when, label }) => (
              <MenuItem
                key={when}
                disabled={!editing.canAdd}
                onClick={() => {
                  if (opened?.kind === 'add') editing.onAdd(opened.step, when);
                  setOpened(null);
                }}
              >
                {label}
              </MenuItem>
            ))}
          </Menu>
          <Menu
            open={opened?.kind === 'edge'}
            anchorReference="anchorPosition"
            anchorPosition={opened?.kind === 'edge' ? { left: opened.x, top: opened.y } : undefined}
            disableRestoreFocus
            onClose={() => setOpened(null)}
          >
            <ListSubheader>
              {opened?.kind === 'edge' &&
                `Step ${opened.to + 1} starts after step ${opened.from + 1}`}
            </ListSubheader>
            {LINES.map(({ when, label }) => (
              <MenuItem
                key={when}
                selected={
                  opened?.kind === 'edge' &&
                  edges.some(
                    (edge) =>
                      edge.from === opened.from && edge.to === opened.to && edge.when === when
                  )
                }
                onClick={() => {
                  if (opened?.kind === 'edge') editing.onCondition(opened.from, opened.to, when);
                  setOpened(null);
                }}
              >
                {label}
              </MenuItem>
            ))}
            <MenuItem
              sx={{ color: 'error.main' }}
              onClick={() => {
                if (opened?.kind === 'edge') editing.onCondition(opened.from, opened.to, null);
                setOpened(null);
              }}
            >
              Remove this link
            </MenuItem>
          </Menu>
        </>
      )}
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
