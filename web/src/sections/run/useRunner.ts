import { useRef, useState } from 'react';

import { handleRun } from './handleRun.ts';
import { formatCommandLine } from './cli.ts';
import type { RunCommand } from './command.ts';
import type { RunResult } from './OutputView.tsx';

/** Runs commands and keeps their results, newest first. */
export function useRunner() {
  const [results, setResults] = useState<RunResult[]>([]);
  const nextId = useRef(0);

  const run = async (command: RunCommand) => {
    nextId.current += 1;
    const id = nextId.current;
    const entry: RunResult = {
      id,
      command: formatCommandLine(command),
      submittedAt: Date.now(),
      status: 'running',
      output: '',
    };
    setResults((current) => [entry, ...current]);

    let outcome: Partial<RunResult>;
    try {
      const { failed, ...done } = await handleRun(command);
      // The same command, on just the minions where it failed.
      const retry =
        failed.length > 0 && command.client !== 'ssh'
          ? { ...command, tgt: failed.join(','), tgtType: 'list', retryOf: failed.length }
          : undefined;
      outcome = { status: 'success', ...done, retry };
    } catch (error) {
      outcome = {
        status: 'error',
        output: error instanceof Error ? error.message : 'The command failed.',
      };
    }
    setResults((current) =>
      current.map((result) => (result.id === id ? { ...result, ...outcome } : result))
    );
  };

  return { results, run, clear: () => setResults([]) };
}
