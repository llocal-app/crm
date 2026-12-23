/** A person's own CSV file: a formula in it is only text, and a number has the decimal mark their separator leaves free. */
export function takeOut(name: string, lines: (string | number)[][], separator: string) {
  const cell = (v: string | number) => {
    const said = typeof v === 'number' ? (separator === ';' ? `${v}`.replace('.', ',') : `${v}`) : /^[=+\-@\t\r]/.test(v) ? `'${v}` : v;
    return /[",;\r\n]/.test(said) ? `"${said.replaceAll('"', '""')}"` : said;
  };
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob(['\ufeff' + lines.map(l => l.map(cell).join(separator)).join('\r\n')], { type: 'text/csv;charset=utf-8' }));
  link.download = `${name}.csv`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 10_000);
}
