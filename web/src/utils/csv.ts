export const csvCell = (value: unknown) => {
  if (value === null || value === undefined) return '';
  const text = typeof value === 'object' ? JSON.stringify(value) : String(value);
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
};

export const toCsv = (rows: unknown[][]) =>
  rows.map((cells) => cells.map(csvCell).join(',')).join('\n');

/** Keeps spreadsheets from running text that others entered, such as =HYPERLINK(…), as a formula. */
export const plainText = (text = '') => (/^[=+\-@\t\r]/.test(text) ? `'${text}` : text);
