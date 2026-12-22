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
