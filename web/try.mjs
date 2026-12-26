import { chromium } from '@playwright/test';
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
const js = readFileSync('/tmp/lane-pics/try/out.js', 'utf8'), dir = '/tmp/lane-pics/photos/';
const server = createServer((q, r) => { if (q.url === '/') { r.setHeader('content-type', 'text/html'); return r.end('<script src=/js></script>'); } if (q.url === '/js') return r.end(js); r.end(readFileSync(dir + decodeURIComponent(q.url.slice(1)))); }).listen(8849);
const browser = await chromium.launch({ args: ['--no-proxy-server'] }), page = await browser.newPage();
page.on('pageerror', e => console.log('error', e.message));
await page.goto('http://127.0.0.1:8849/');
// A phone's photo of 12 megapixels, by enlarging a real one and giving it the grain of a sensor.
const big = await page.evaluate(async () => {
  const from = await createImageBitmap(await (await fetch('/2569067123_aca715a2ee_o.jpg')).blob()), c = new OffscreenCanvas(4032, 3024), x = c.getContext('2d');
  x.imageSmoothingQuality = 'high'; x.drawImage(from, 0, 0, 4032, 3024);
  const d = x.getImageData(0, 0, 4032, 3024);
  for (let i = 0; i < d.data.length; i += 4) { const n = (Math.random() - .5) * 14; d.data[i] += n; d.data[i + 1] += n; d.data[i + 2] += n; }
  x.putImageData(d, 0, 0);
  const b = await c.convertToBlob({ type: 'image/jpeg', quality: .9 });
  return [...new Uint8Array(await b.arrayBuffer())];
});
writeFileSync(dir + 'phone.jpg', Buffer.from(big));
for (const name of readdirSync(dir)) {
  const got = await page.evaluate(async name => {
    const given = await (await fetch('/' + encodeURIComponent(name))).blob(), at = performance.now();
    const d = await redraw(given, { whole: false }), took = performance.now() - at;
    const kb = b => b ? Math.round(b.size / 1024) + ' KB ' + b.type.slice(6) : '-';
    const all = {}; 
    const bmp = await createImageBitmap(given);
    for (const side of [360, 480, 640, 720]) { const by = Math.min(1, side / Math.max(bmp.width, bmp.height)), c = new OffscreenCanvas(bmp.width * by, bmp.height * by); const x = c.getContext('2d'); x.imageSmoothingQuality = 'high'; x.drawImage(bmp, 0, 0, c.width, c.height); all[side] = Math.round((await c.convertToBlob({ type: 'image/webp', quality: .7 })).size / 1024); }
    return `${name}: ${kb(given)} ${JSON.stringify(told(new Uint8Array(await given.arrayBuffer())))} -> ${d.width}x${d.height} ${kb(d.file)}, small ${kb(d.small)}, ${Math.round(took)} ms; previews ${JSON.stringify(all)}`;
  }, name);
  console.log(got);
}
await browser.close(); server.close();
