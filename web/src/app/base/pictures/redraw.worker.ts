import { Asked, redraw } from './redraw';

addEventListener('message', ({ data: { given, asked } }: MessageEvent<{ given: Blob; asked: Asked }>) => {
  redraw(given, asked).then(drawn => postMessage({ drawn }), () => postMessage({}));
});
