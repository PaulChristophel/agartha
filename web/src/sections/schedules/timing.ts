import { format } from 'date-fns';
import { toZonedTime, fromZonedTime } from 'date-fns-tz';

export type Repeat = 'once' | 'hourly' | 'daily' | 'weekly' | 'monthly' | 'cron';

/** What the form asks for. Only some fields matter, depending on how the job repeats. */
export interface Timing {
  repeat: Repeat;
  /** Local time in the chosen time zone, as a datetime-local input writes it. */
  once: string;
  /** The minute of hourly jobs. */
  minute: number;
  time: string;
  /** 0 is Sunday. */
  weekdays: number[];
  day: number;
  cron: string;
}

export const WEEKDAYS = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
];

export const newTiming: Timing = {
  repeat: 'daily',
  once: '',
  minute: 0,
  time: '03:00',
  weekdays: [1],
  day: 1,
  cron: '0 3 * * *',
};

export const browserTimeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

const isNumber = (value: string, from: number, to: number) =>
  /^\d{1,2}$/.test(value) && Number(value) >= from && Number(value) <= to;

/** Finds the simplest way to show a stored schedule in the form. */
export function readTiming(cron: string, runAt: string | null, timeZone: string): Timing {
  if (runAt) {
    const once = format(toZonedTime(runAt, timeZone), "yyyy-MM-dd'T'HH:mm");
    return { ...newTiming, repeat: 'once', once };
  }
  const timing = { ...newTiming, cron };
  const [minute = '', hour = '', day = '', month = '', weekday = '', more] = cron
    .trim()
    .split(/\s+/);
  if (more !== undefined || !isNumber(minute, 0, 59) || month !== '*') {
    return { ...timing, repeat: 'cron' };
  }
  if (hour === '*' && day === '*' && weekday === '*') {
    return { ...timing, repeat: 'hourly', minute: Number(minute) };
  }
  if (!isNumber(hour, 0, 23)) return { ...timing, repeat: 'cron' };
  const time = `${hour.padStart(2, '0')}:${minute.padStart(2, '0')}`;
  if (day === '*' && weekday === '*') return { ...timing, repeat: 'daily', time };
  if (day === '*' && /^[0-6](,[0-6])*$/.test(weekday)) {
    return { ...timing, repeat: 'weekly', time, weekdays: weekday.split(',').map(Number) };
  }
  if (isNumber(day, 1, 31) && weekday === '*') {
    return { ...timing, repeat: 'monthly', time, day: Number(day) };
  }
  return { ...timing, repeat: 'cron' };
}

/** Returns what to store, or what is missing. */
export function writeTiming(
  timing: Timing,
  timeZone: string
): { cron: string; run_at: string | null; error: string } {
  const result = (cron: string, error = '') => ({ cron, run_at: null, error });
  if (timing.repeat === 'once') {
    const time = timing.once ? fromZonedTime(timing.once, timeZone) : new Date(NaN);
    return Number.isNaN(time.getTime())
      ? result('', 'Choose when to run the job.')
      : { cron: '', run_at: time.toISOString(), error: '' };
  }
  if (timing.repeat === 'hourly') {
    return Number.isInteger(timing.minute) && timing.minute >= 0 && timing.minute <= 59
      ? result(`${timing.minute} * * * *`)
      : result('', 'The minute must be between 0 and 59.');
  }
  if (timing.repeat === 'cron') {
    const fields = timing.cron.trim().split(/\s+/);
    return fields.length === 5
      ? result(fields.join(' '))
      : result('', 'A cron expression has five fields.');
  }
  const [hour, minute] = timing.time.split(':').map(Number);
  if (!timing.time || Number.isNaN(hour) || Number.isNaN(minute)) {
    return result('', 'Choose a time.');
  }
  if (timing.repeat === 'daily') return result(`${minute} ${hour} * * *`);
  if (timing.repeat === 'weekly') {
    return timing.weekdays.length > 0
      ? result(
          `${minute} ${hour} * * ${[...timing.weekdays].sort((one, other) => one - other).join(',')}`
        )
      : result('', 'Choose at least one day.');
  }
  return Number.isInteger(timing.day) && timing.day >= 1 && timing.day <= 31
    ? result(`${minute} ${hour} ${timing.day} * *`)
    : result('', 'The day must be between 1 and 31.');
}

/** Where the Git server sends a webhook. */
export const webhookAddress = (path: string) => `${window.location.origin}${path}`;

/** Names what a webhook told about. */
export const describeTrigger = ({ branch, tag, repository, commit = '' }: Record<string, string>) =>
  `${tag ? `tag ${tag}` : `push to ${branch}`}${repository ? ` of ${repository}` : ''}, commit ${commit.slice(0, 8)}`;

/** Describes which webhooks start a job. */
export const describeWebhook = ({ event, pattern }: { event: string; pattern: string }) =>
  event === 'tag'
    ? `After a new tag${pattern && ` ${pattern}`}`
    : `After a push${pattern && ` to ${pattern}`}`;

/** Describes when a schedule runs. */
export function describeTiming(cron: string, runAt: string | null, timeZone: string): string {
  const timing = readTiming(cron, runAt, timeZone);
  switch (timing.repeat) {
    case 'once':
      return `Once, ${timing.once.replace('T', ' ')}`;
    case 'hourly':
      return `Every hour at minute ${timing.minute}`;
    case 'daily':
      return `Daily at ${timing.time}`;
    case 'weekly':
      return `${timing.weekdays.map((day) => WEEKDAYS[day]).join(', ')} at ${timing.time}`;
    case 'monthly':
      return `Monthly on day ${timing.day} at ${timing.time}`;
    default:
      return cron;
  }
}
