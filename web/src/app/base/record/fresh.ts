import { app } from '../manifest';

// The fields an Admin made in this browser in the last day. A record offers each at once, empty
// or not, where its maker can see it landed; everyone else meets it as any other field.

const key = () => `${app.id}.fresh-fields`;
const day = 86_400_000;

function read(): Record<string, number> {
  try {
    return JSON.parse(localStorage.getItem(key()) ?? '{}');
  } catch {
    return {};
  }
}

/** The fields of an object made here lately, by name. */
export function freshFields(object: string): string[] {
  return Object.entries(read()).filter(([at, made]) => at.startsWith(object + '.') && Date.now() - made < day).map(([at]) => at.slice(object.length + 1));
}

/** Notes a field just made. */
export function madeField(object: string, name: string) {
  const all = Object.fromEntries(Object.entries(read()).filter(([, made]) => Date.now() - made < day));
  try {
    localStorage.setItem(key(), JSON.stringify({ ...all, [`${object}.${name}`]: Date.now() }));
  } catch {
    // A browser that keeps nothing shows the field under All fields, as before.
  }
}
