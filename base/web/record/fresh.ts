import { app } from '../manifest';

const key = () => `${app.id}.fresh-fields`;
const day = 86_400_000;

function read(): Record<string, number> {
  try {
    return JSON.parse(localStorage.getItem(key()) ?? '{}');
  } catch {
    return {};
  }
}

export function freshFields(object: string): string[] {
  return Object.entries(read()).filter(([at, made]) => at.startsWith(object + '.') && Date.now() - made < day).map(([at]) => at.slice(object.length + 1));
}

export function madeField(object: string, name: string) {
  const all = Object.fromEntries(Object.entries(read()).filter(([, made]) => Date.now() - made < day));
  try {
    localStorage.setItem(key(), JSON.stringify({ ...all, [`${object}.${name}`]: Date.now() }));
  } catch {
  }
}
