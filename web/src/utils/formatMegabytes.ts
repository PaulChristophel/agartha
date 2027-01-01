const UNITS = ['MB', 'GB', 'TB', 'PB'];

/** Shows an amount of memory that Salt reports in MB, such as 15953 as 15.6 GB. */
export default function formatMegabytes(megabytes: unknown): string {
  if (typeof megabytes !== 'number' || !Number.isFinite(megabytes)) return 'N/A';
  let size = megabytes;
  let unit = 0;
  while (size >= 1024 && unit < UNITS.length - 1) {
    size /= 1024;
    unit += 1;
  }
  return `${Number(size.toFixed(1))} ${UNITS[unit]}`;
}
