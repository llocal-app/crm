/** How large a picture is on a screen, whether it moves, and one to show it by where there are many. */
export interface Drawn { width: number; height: number; moves: boolean; small?: Blob; file?: Blob }
export interface Asked { whole: boolean; most?: number }

const screen = 2560;
const preview = 640;
/** A picture no larger than this, with nothing of its taking in it, goes as it is. */
const slight = 200 << 10;
/** Drawn again until it is no larger than this: less sharp first, then smaller. */
const enough = 400 << 10;
const tries: [side: number, quality: number][] = [[screen, 0.82], [screen, 0.7], [screen, 0.55], [2048, 0.55], [1600, 0.5]];

type Canvas = OffscreenCanvas | HTMLCanvasElement;

function sheet(width: number, height: number): Canvas {
  if (typeof OffscreenCanvas !== 'undefined') return new OffscreenCanvas(width, height);
  return Object.assign(document.createElement('canvas'), { width, height });
}

function drawn(from: ImageBitmap, most: number) {
  const by = Math.min(1, most / Math.max(from.width, from.height)), on = sheet(Math.max(1, Math.round(from.width * by)), Math.max(1, Math.round(from.height * by)));
  const pen = on.getContext('2d') as CanvasRenderingContext2D;
  pen.imageSmoothingQuality = 'high';
  pen.drawImage(from, 0, 0, on.width, on.height);
  return { on, pen };
}

const encoded = (on: Canvas, type: string, quality: number): Promise<Blob> =>
  'convertToBlob' in on ? on.convertToBlob({ type, quality }) : new Promise((done, failed) => on.toBlob(b => (b ? done(b) : failed(new Error(type))), type, quality));

/** WebP or JPEG, whichever is smaller. A browser that writes no WebP gives a PNG for it, which is kept only where a JPEG would lose what shows through. */
async function smaller(on: Canvas, quality: number, clear: boolean) {
  const kinds = await Promise.all((clear ? ['image/webp'] : ['image/webp', 'image/jpeg']).map(type => encoded(on, type, quality)));
  return kinds.reduce((a, b) => (b.size < a.size ? b : a));
}

const clears = ({ on, pen }: ReturnType<typeof drawn>) => pen.getImageData(0, 0, on.width, on.height).data.some((v, i) => i % 4 === 3 && v < 255);

const ascii = (b: Uint8Array, at: number, n: number) => String.fromCharCode(...b.subarray(at, at + n));

/** What a file's own parts say of it: whether every browser shows its kind, whether it moves, and whether it tells of where, when or by what it was taken. */
export function told(b: Uint8Array): { shown: boolean; moves: boolean; telling: boolean } {
  const view = new DataView(b.buffer, b.byteOffset, b.byteLength), parts: string[] = [];
  if (b[0] === 0xff && b[1] === 0xd8) {
    for (let at = 2; at + 4 < b.length && b[at] === 0xff && b[at + 1] !== 0xda; at += 2 + view.getUint16(at + 2)) parts.push(b[at + 1] === 0xe1 ? 'taken' : '');
    return { shown: true, moves: false, telling: parts.includes('taken') };
  }
  if (ascii(b, 1, 3) === 'PNG') {
    for (let at = 8; at + 8 < b.length; at += 12 + view.getUint32(at)) parts.push(ascii(b, at + 4, 4));
    return { shown: true, moves: parts.includes('acTL'), telling: ['eXIf', 'iTXt', 'tEXt', 'zTXt'].some(p => parts.includes(p)) };
  }
  if (ascii(b, 0, 4) === 'RIFF' && ascii(b, 8, 4) === 'WEBP') {
    const flags = ascii(b, 12, 4) === 'VP8X' ? b[20] : 0;
    return { shown: true, moves: !!(flags & 2), telling: !!(flags & 12) };
  }
  if (ascii(b, 0, 4) === 'GIF8') {
    let frames = 0;
    for (let at = b.indexOf(0x21); at >= 0 && frames < 2; at = b.indexOf(0x21, at + 1)) if (b[at + 1] === 0xf9 && b[at + 2] === 4) frames++;
    return { shown: true, moves: frames > 1, telling: false };
  }
  return { shown: false, moves: false, telling: true };
}

/** Seen is the same picture as the page has opened it, where it could not be opened here. */
export async function redraw(given: Blob, { whole, most = screen }: Asked, seen: ImageBitmapSource = given): Promise<Drawn> {
  const { shown, moves, telling } = told(new Uint8Array(await given.arrayBuffer()));
  const picture = await createImageBitmap(seen, { imageOrientation: 'from-image' }), { width, height } = picture, side = Math.max(width, height);
  try {
    const little = drawn(picture, Math.min(preview, most)), clear = clears(little);
    const small = side > preview || moves || given.size > slight ? await smaller(little.on, 0.7, clear) : undefined;
    if (whole || moves || (shown && !telling && side <= most && given.size <= slight)) return { width, height, moves, small };
    let best: Blob | undefined, size = { width, height };
    for (const [to, quality] of tries) {
      if (best && to >= side && to < screen) continue;
      const { on } = drawn(picture, Math.min(to, most)), made = await smaller(on, quality, clear);
      if (!best || made.size < best.size) { best = made; size = { width: on.width, height: on.height }; }
      if (best.size <= Math.min(enough, given.size)) break;
    }
    return shown && !telling && side <= most && best!.size >= given.size ? { width, height, moves, small } : { ...size, moves, small, file: best };
  } finally {
    picture.close();
  }
}
