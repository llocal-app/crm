import type { Signal, Type, WritableSignal } from '@angular/core';
import type { Rec } from '../api';
import type { Page } from '../manifest';
import type { Meaning } from '../marks/marks';
import { made, partOf } from '../parts';

declare module '../parts' {
  interface Places { list: new (page: ListPage) => ListKind }
}

export interface ListPage { object: Signal<string>; rows: Signal<Rec[]>; selected: WritableSignal<Set<number>> }
export interface BulkAct { glyph: Meaning; word: string; wide?: boolean; run: (from: HTMLElement) => void }
export interface Column { word: string; cell: Type<unknown>; of: Map<number, unknown> }

export class ListKind {
  readonly panel?: Type<unknown>;
  constructor(protected readonly page: ListPage) {}
  starts(): Page[] { return []; }
  acts(): BulkAct[] { return []; }
  column(): Column | undefined { return undefined; }
}

export const listKind = (page: ListPage) => made(page.object, object => new (partOf('list', object) ?? ListKind)(page));
