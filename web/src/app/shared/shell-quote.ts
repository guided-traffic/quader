/** A POSIX shell word for `value`: single quotes, with an embedded single quote closed and escaped. */
export const shellQuote = (value: string): string => `'${value.replaceAll("'", "'\\''")}'`;
