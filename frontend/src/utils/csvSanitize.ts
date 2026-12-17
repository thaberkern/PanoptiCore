/**
 * Prevents CSV Formula Injection (CSV Injection / CWE-1236) when exporting user-controlled
 * values to CSV files opened in Excel / LibreOffice Calc.
 * Any value starting with =, +, -, @, \t, or \r is prefixed with a single quote (').
 */
export function sanitizeCSVCell(raw: string): string {
  if (!raw) return "";
  const first = raw[0];
  const escaped =
    first === "=" || first === "+" || first === "-" || first === "@" || first === "\t" || first === "\r"
      ? `'${raw}`
      : raw;
  return `"${escaped.replace(/"/g, '""')}"`;
}
