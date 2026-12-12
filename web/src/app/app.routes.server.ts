import { RenderMode, ServerRoute } from '@angular/ssr';

// "/" is prerendered at build time into the page every path opens with; the others render
// in the browser. Nothing renders on a server at run time.
export const serverRoutes: ServerRoute[] = [
  { path: '', renderMode: RenderMode.Prerender },
  { path: '**', renderMode: RenderMode.Client },
];
