import type { Asked, Drawn } from './redraw';

/** What the server is told of a picture beside its file; small is in base64. */
export interface Said { width: number; height: number; moves: boolean; small?: string }
/** A picture as it is sent. Unread is one this browser can't open: it goes as it came, for whoever can. */
export interface Ready { file: File; said?: Said; unread?: boolean }

const picture = (f: File) => /^image\/(?!svg)/.test(f.type) || /\.hei[cf]$/i.test(f.name);

export async function based(b: Blob) {
  const bytes = new Uint8Array(await b.arrayBuffer());
  let out = '';
  for (let at = 0; at < bytes.length; at += 8192) out += String.fromCharCode(...bytes.subarray(at, at + 8192));
  return btoa(out);
}

let painter: Worker | undefined;
let last: Promise<unknown> = Promise.resolve();

// What nothing but a page can open, or draw, is drawn on the page.
async function here(given: Blob, asked: Asked): Promise<Drawn | undefined> {
  const img = new Image();
  img.src = URL.createObjectURL(given);
  try {
    await img.decode();
    return await (await import('./redraw')).redraw(given, asked, img);
  } catch {
    return undefined;
  } finally {
    URL.revokeObjectURL(img.src);
  }
}

async function apart(given: Blob, asked: Asked): Promise<Drawn | undefined> {
  if (typeof OffscreenCanvas === 'undefined') return undefined;
  painter ??= new Worker(new URL('./redraw.worker', import.meta.url), { type: 'module' });
  const by = painter;
  return new Promise(done => {
    by.onmessage = ({ data }) => done(data.drawn);
    // A picture too large for it ends it: the next has another.
    by.onerror = () => { by.terminate(); painter = undefined; done(undefined); };
    by.postMessage({ given, asked });
  });
}

export function redrawn(given: Blob, asked: Asked): Promise<Drawn | undefined> {
  // Off the page's own thread, where the browser can draw there, and one at a time: a phone holds few pictures whole.
  const next = last.then(async () => (await apart(given, asked)) ?? here(given, asked));
  last = next;
  return next;
}

const endings: Record<string, string> = { 'image/webp': 'webp', 'image/jpeg': 'jpg', 'image/png': 'png' };

/** A file ready to send: a picture drawn again to what a screen needs, upright and without its place and camera, unless it is to go whole. */
export async function ready(file: File, whole = false): Promise<Ready> {
  if (!picture(file)) return { file };
  const drawn = await redrawn(file, { whole });
  if (!drawn) return { file, unread: true };
  const { width, height, moves, small } = drawn, said = { width, height, moves, small: small && (await based(small)) };
  return { said, file: drawn.file ? new File([drawn.file], file.name.replace(/\.\w+$/, '') + '.' + endings[drawn.file.type], { type: drawn.file.type }) : file };
}
