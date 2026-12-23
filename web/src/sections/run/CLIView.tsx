import '@xterm/xterm/css/xterm.css';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import React, { useRef, useEffect } from 'react';

import Box from '@mui/material/Box';
import Typography from '@mui/material/Typography';

import { ANSI_COLORS } from 'src/utils/saltOutput.ts';

import { handleRun } from './handleRun.ts';
import { isBackgroundBatch } from './command.ts';
import { fetchCompletions } from './completions.ts';
import { completeWord, parseCommandLine } from './cli.ts';
import { describeReach, reachToConfirm } from './reach.ts';
import { recentCommands, rememberCommand } from './recentCommands.ts';

const PROMPT = '$ ';

const commonPrefix = (words: string[]) =>
  words.reduce((prefix, word) => {
    let length = 0;
    while (length < prefix.length && prefix[length] === word[length]) length += 1;
    return prefix.slice(0, length);
  });

/** Pasted line breaks become spaces, so that a paste never runs a command by itself. */
const toSingleLine = (text: string) => text.replace(/[\r\n\t]+/g, ' ').replace(/\p{Cc}/gu, '');

/** Connects a small line editor to the terminal. Returns a function that disconnects it. */
function attachShell(terminal: Terminal, initialLine: string) {
  const history = recentCommands().map((command) => command.line);
  let historyIndex = history.length;
  let line = toSingleLine(initialLine);
  let cursor = line.length;
  let running = 0;
  // Set while a question waits for its answer.
  let answer: ((yes: boolean) => void) | null = null;
  let commands = 0;
  let disposed = false;
  let completions = { minions: [] as string[], functions: [] as string[] };

  void fetchCompletions().then((result) => {
    completions = result;
  });

  const prompt = () => terminal.write(`${PROMPT}${line}`);

  const rowsOf = (length: number) => Math.floor((PROMPT.length + length) / terminal.cols);

  const redraw = (nextLine: string, nextCursor: number) => {
    const up = rowsOf(cursor);
    line = nextLine;
    cursor = nextCursor;
    let output = `${up > 0 ? `\x1b[${up}A` : ''}\r\x1b[J${PROMPT}${line}`;
    // A full last row leaves the cursor pending on that row, so move it on explicitly.
    if ((PROMPT.length + line.length) % terminal.cols === 0) output += '\r\n';
    const back = rowsOf(line.length) - rowsOf(cursor);
    if (back > 0) output += `\x1b[${back}A`;
    const column = (PROMPT.length + cursor) % terminal.cols;
    output += `\r${column > 0 ? `\x1b[${column}C` : ''}`;
    terminal.write(output);
  };

  const insert = (text: string) =>
    redraw(line.slice(0, cursor) + text + line.slice(cursor), cursor + text.length);

  const execute = async (text: string) => {
    commands += 1;
    const id = commands;
    running = id;
    let output: string;
    try {
      const command = parseCommandLine(text);
      rememberCommand(text);
      const reach = await reachToConfirm(command);
      if (disposed || running !== id) return;
      if (reach) {
        terminal.write(`This runs on ${describeReach(reach)}. Continue? [y/N] `);
        const yes = await new Promise<boolean>((resolve) => {
          answer = resolve;
        });
        if (disposed || running !== id) return;
        terminal.write(yes ? 'y\r\n' : 'n\r\n');
        if (!yes) {
          running = 0;
          prompt();
          return;
        }
      }
      if (isBackgroundBatch(command)) {
        terminal.writeln('Running as a background batch. Press Ctrl+C to stop waiting for it.');
      }
      ({ output } = await handleRun(command));
    } catch (error) {
      output = `\x1b[31m${error instanceof Error ? error.message : 'The command failed.'}\x1b[0m`;
    }
    // Ctrl+C returns to the prompt while the job carries on, so drop output that arrives later.
    if (disposed || running !== id) return;
    running = 0;
    terminal.writeln(output.trimEnd());
    prompt();
  };

  const submit = () => {
    redraw(line, line.length);
    terminal.write('\r\n');
    const text = line.trim();
    line = '';
    cursor = 0;
    if (text && history.at(-1) !== text) history.push(text);
    historyIndex = history.length;
    if (text === 'clear') terminal.clear();
    if (!text || text === 'clear') prompt();
    else void execute(text);
  };

  const complete = () => {
    const { word, candidates } = completeWord(
      line.slice(0, cursor),
      completions.minions,
      completions.functions
    );
    if (candidates.length === 0) return;
    const suffix = commonPrefix(candidates).slice(word.length);
    if (candidates.length === 1) {
      insert(`${suffix} `);
    } else if (suffix) {
      insert(suffix);
    } else {
      const position = cursor;
      redraw(line, line.length);
      const more = candidates.length > 50 ? `  (+${candidates.length - 50} more)` : '';
      terminal.write(`\r\n${candidates.slice(0, 50).join('  ')}${more}\r\n`);
      cursor = 0;
      redraw(line, position);
    }
  };

  const recall = (step: number) => {
    historyIndex = Math.min(Math.max(historyIndex + step, 0), history.length);
    const recalled = history[historyIndex] ?? '';
    redraw(recalled, recalled.length);
  };

  const keys: Record<string, () => void> = {
    '\r': submit,
    '\t': complete,
    '\x7f': () => {
      if (cursor > 0) redraw(line.slice(0, cursor - 1) + line.slice(cursor), cursor - 1);
    },
    '\x1b[3~': () => redraw(line.slice(0, cursor) + line.slice(cursor + 1), cursor),
    '\x1b[A': () => recall(-1),
    '\x1b[B': () => recall(1),
    '\x1b[C': () => redraw(line, Math.min(cursor + 1, line.length)),
    '\x1b[D': () => redraw(line, Math.max(cursor - 1, 0)),
    '\x1b[H': () => redraw(line, 0),
    '\x1b[F': () => redraw(line, line.length),
    '\x01': () => redraw(line, 0),
    '\x05': () => redraw(line, line.length),
    '\x15': () => redraw(line.slice(cursor), 0),
  };

  terminal.writeln("Type a salt command, for example: salt '*' test.ping");
  terminal.writeln(
    'Tab completes minions, functions and options. Use --client= for other clients.'
  );
  prompt();

  const subscription = terminal.onData((data) => {
    if (data === '\x03') {
      redraw(line, line.length);
      running = 0;
      answer = null;
      line = '';
      cursor = 0;
      terminal.write('^C\r\n');
      prompt();
    } else if (answer) {
      const reply = answer;
      answer = null;
      // Only a typed y agrees. Pasted text could start with one by chance.
      reply(data === 'y' || data === 'Y');
    } else if (running) {
      // Input is ignored until the command returns.
    } else if (Object.hasOwn(keys, data)) {
      keys[data]();
    } else if (!data.startsWith('\x1b')) {
      const text = toSingleLine(data);
      if (text) insert(text);
    }
  });

  return () => {
    disposed = true;
    subscription.dispose();
  };
}

/** `initialLine` fills in the first prompt without running it. */
const CLIView: React.FC<{ initialLine?: string }> = ({ initialLine = '' }) => {
  const firstLine = useRef(initialLine);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;

    const terminal = new Terminal({
      cursorBlink: true,
      convertEol: true,
      theme: {
        background: '#000000',
        foreground: '#e5e5e5',
        red: ANSI_COLORS['0;31'],
        green: ANSI_COLORS['0;32'],
        cyan: ANSI_COLORS['0;36'],
        brightRed: ANSI_COLORS['0;1;31'],
        brightYellow: ANSI_COLORS['0;1;33'],
      },
    });
    const fitAddon = new FitAddon();
    terminal.loadAddon(fitAddon);
    terminal.open(container);
    fitAddon.fit();
    const detach = attachShell(terminal, firstLine.current);
    terminal.focus();

    const observer = new ResizeObserver(() => fitAddon.fit());
    observer.observe(container);
    return () => {
      observer.disconnect();
      detach();
      terminal.dispose();
    };
  }, []);

  return (
    <>
      <Box ref={containerRef} sx={{ height: 500, width: '100%', bgcolor: '#000' }} />
      <Typography variant="caption" sx={{ color: 'text.secondary' }}>
        Ctrl+C returns to the prompt. It does not stop a job that has already started.
      </Typography>
    </>
  );
};

export default CLIView;
