import type { Page } from '@playwright/test';
import { createServer, Server } from 'node:http';

export interface Heard { tool: string; who: string; args: any }
/** What a tool says to somebody: a promise that never comes is an app that is slow, and what is thrown one that refuses. */
export type Tool = (who: string, args: any) => unknown;

/** An app linked to this one, as its door answers: its tools, for whoever asks, and what it was asked. */
export class StandIn {
  heard: Heard[] = [];
  tools: Record<string, Tool> = {};
  private server?: Server;
  constructor(readonly port: number) {}
  get address() { return `http://127.0.0.1:${this.port}`; }

  async open() {
    this.server = createServer(async (req, res) => {
      let sent = '';
      for await (const some of req) sent += some;
      const { method, params } = JSON.parse(sent || '{}'), who = (JSON.parse((req.headers['x-llocal-linked'] as string) ?? '{}').email ?? '').split('@')[0];
      const answer = (result: unknown) => res.setHeader('Content-Type', 'application/json').end(JSON.stringify({ jsonrpc: '2.0', id: 1, result }));
      if (method === 'tools/list') return answer({ tools: Object.keys(this.tools).map(name => ({ name, annotations: { readOnlyHint: true }, _meta: { 'app.llocal/route': `GET /${name}` } })) });
      this.heard.push({ tool: params.name, who, args: params.arguments });
      try {
        answer({ content: [{ type: 'text', text: JSON.stringify((await this.tools[params.name]?.(who, params.arguments)) ?? {}) }] });
      } catch (e) {
        answer({ content: [{ type: 'text', text: (e as Error).message }], isError: true });
      }
    });
    await new Promise<void>(open => this.server!.listen(this.port, '127.0.0.1', open));
  }
  shut() { this.server?.closeAllConnections(); this.server?.close(); }
  told(tool: string) { return this.heard.filter(h => h.tool === tool).map(h => `${h.who} ${JSON.stringify(h.args)}`); }
}

/** Gives what llocal's own line on a page's stream does: somebody has something new in another app. */
export async function rings(page: Page) {
  await page.addInitScript(() => {
    const all: EventSource[] = ((window as any).streams = []), Real = window.EventSource;
    window.EventSource = class extends Real { constructor(url: string | URL) { super(url); all.push(this); } };
  });
  return () => page.evaluate(() => (window as any).streams.at(-1).dispatchEvent(new MessageEvent('rang', { data: '{}' })));
}
