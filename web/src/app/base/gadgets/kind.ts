import { Type } from '@angular/core';
import { Rec } from '../api';
import { add, partOf } from '../parts';
import type { Tile } from '../reports/api';
import { NoteBody } from './note';
import { ShortlistBody } from './shortlist';
import { StarredBody } from './starred';
import { StreamBody } from './stream';

declare module '../parts' {
  interface Places { gadget: GadgetKind }
}

export interface GadgetKind { body: Type<unknown>; picture?: string; sized?: boolean; link?: (tile: Tile, data: unknown) => { path: unknown[]; query?: Rec } | undefined }

const listed = (_: Tile, data: any) => (data?.object ? { path: ['/o', data.object], query: data.view ? { view: data.view } : { scope: data.scope } } : undefined);
add('gadget', 'list', { body: ShortlistBody, sized: true, link: listed });
add('gadget', 'mine', { body: ShortlistBody, sized: true, link: listed });
add('gadget', 'watched', { body: ShortlistBody, sized: true, link: listed });
add('gadget', 'stream', { body: StreamBody });
add('gadget', 'starred', { body: StarredBody });
add('gadget', 'note', { body: NoteBody });

export const gadgetKind = (kind: string) => partOf('gadget', kind);
