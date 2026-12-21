import type { StepAfter } from 'src/hooks/savedJobs/useSavedJobs.ts';

interface Followed {
  /** Missing if the step before has to succeed. */
  after?: StepAfter[] | null;
  any?: boolean;
}

const VERBS = { success: 'succeeds', failure: 'fails', always: 'ends' } as const;

/** What a step waits for. */
export const conditionsOf = ({ after }: Followed, index: number): StepAfter[] =>
  after ?? (index > 0 ? [{ step: index - 1, when: 'success' }] : []);

/** Says when a step starts, such as “after step 1 fails or step 2 fails”. */
export function describeConditions(step: Followed, index: number): string {
  const conditions = conditionsOf(step, index);
  if (conditions.length === 0) return 'with the rollout';
  return `after ${conditions
    .map((condition) => `step ${condition.step + 1} ${VERBS[condition.when]}`)
    .join(step.any ? ' or ' : ' and ')}`;
}

/** Whether the steps do more than follow one another. */
export const branches = (steps: Followed[]) =>
  steps.some((step, index) => {
    const conditions = conditionsOf(step, index);
    return (
      index > 0 &&
      !(
        conditions.length === 1 &&
        conditions[0].step === index - 1 &&
        conditions[0].when === 'success'
      )
    );
  });

interface Cell {
  column: number;
  row: number;
}

export interface Edge {
  from: number;
  to: number;
  when: StepAfter['when'];
  /** The cells that the line passes, with those of its steps. */
  path: Cell[];
}

/**
 * Places steps in columns, each to the right of those that it follows. Lines that pass a column get
 * a place in it, so that they don’t cross a step.
 */
export function layOut(steps: Followed[]): {
  cells: Cell[];
  edges: Edge[];
  columns: number;
  rows: number;
} {
  const conditions = steps.map(conditionsOf);
  const columns: number[] = [];
  conditions.forEach((after, index) => {
    columns[index] = Math.max(-1, ...after.map(({ step }) => columns[step])) + 1;
  });
  const taken = new Set<string>();
  const place = (column: number, wanted: number): Cell => {
    for (let distance = 0; ; distance += 1) {
      const row = [wanted + distance, wanted - distance].find(
        (candidate) => candidate >= 0 && !taken.has(`${column} ${candidate}`)
      );
      if (row !== undefined) {
        taken.add(`${column} ${row}`);
        return { column, row };
      }
    }
  };
  const cells: Cell[] = [];
  const edges: Edge[] = conditions.flatMap((after, to) =>
    after.map(({ step, when }) => ({ from: step, to, when, path: [] }))
  );
  const count = Math.max(...columns, -1) + 1;
  for (let column = 0; column < count; column += 1) {
    const start = (edge: Edge) => {
      if (edge.path.length === 0) edge.path.push(cells[edge.from]);
      return edge.path[edge.path.length - 1].row;
    };
    steps.forEach((_, index) => {
      if (columns[index] !== column) return;
      const arriving = edges.filter(({ to }) => to === index);
      const wanted = arriving.length ? Math.min(...arriving.map(start)) : 0;
      cells[index] = place(column, wanted);
      arriving.forEach((edge) => edge.path.push(cells[index]));
    });
    edges
      .filter(({ from, to }) => columns[from] < column && columns[to] > column)
      .forEach((edge) => edge.path.push(place(column, start(edge))));
  }
  return {
    cells,
    edges,
    columns: count,
    rows: Math.max(
      0,
      ...[...cells, ...edges.flatMap(({ path }) => path)].map(({ row }) => row + 1)
    ),
  };
}
