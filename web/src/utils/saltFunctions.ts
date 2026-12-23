/**
 * Splits a list of functions at its commas. Salt stores the functions of a command that ran several
 * at once as a single value, such as {state.sls,cmd.run}, which stays whole.
 */
export const splitFunctions = (list: string): string[] => list.match(/(?:\{[^}]*\}|[^,])+/g) ?? [];

/** Names the function of a return, or all of them if the command ran several at once. */
export const functionLabel = (fun: string): string =>
  /^\{.*\}$/.test(fun) ? fun.slice(1, -1).split(',').join(', ') : fun;
