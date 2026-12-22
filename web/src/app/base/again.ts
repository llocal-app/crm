/**
 * A read to do again whenever something changes, one at a time: changes that come while it runs
 * ask for one more read after it, not one each. Changes faster than the server answers then
 * never keep a screen waiting on an answer that is always about to be replaced.
 */
export function again(read: () => Promise<unknown>) {
  let running = false, more = false;
  const go = async (): Promise<void> => {
    if (running) { more = true; return; }
    running = true;
    try { await read(); } finally {
      running = false;
      if (more) { more = false; go(); }
    }
  };
  return go;
}
