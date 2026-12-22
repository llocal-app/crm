import { Type, inject, signal } from '@angular/core';
import { Toasts } from '../../ui';
import { Rec, refusal } from '../api';
import { brief } from '../format';
import { t } from '../i18n';
import type { Meaning } from '../marks/marks';
import { RecordApi } from '../record/api';
import type { RecordView } from '../record/kind';

export interface Item {
  key: string; id: number; kind: string; glyph: Meaning; title: string; time: string; agent?: boolean; tail?: string; quiet?: string; overdue?: boolean; subject?: string;
  body?: { text: string; at?: boolean; href?: string; path?: string }[]; by?: string; who?: string; meta?: string[]; via?: { id: number; object: string; name: string }; again?: boolean;
  link?: (string | number)[]; label?: string; old?: string; now?: string; stages?: [number, number]; undo?: boolean; fresh?: boolean; own?: boolean; words?: string; sort?: string; whole?: boolean; internal?: boolean;
  files?: { name: string; url?: string }[]; tick?: () => Promise<unknown>; done?: boolean; part?: Type<unknown>; more?: Type<unknown>; beside?: Type<unknown>; of?: unknown;
}
export interface Reading { view(r: Rec, next?: boolean): Item; fresh(r: Rec): boolean }
export interface Filter { key: string; word: string; glyph: Meaning; kinds: string[] }
export interface Writing { key: string; act: string; word: string; glyph: Meaning; part: Type<unknown> }

export const keyOf = (r: Rec) => `${r['kind']}${r['id']}`;

export const who = (name: string | null, id: number | null, me?: number) => (id != null && id === me ? t('timeline.you', 'You') : (name ?? ''));

export class TalkKind {
  readonly hears: string[] = ['*', 'activity'];
  readonly next = signal<Rec[]>([]);
  readonly past = signal<Rec[] | undefined>(undefined);
  readonly body = signal('');
  readonly named = new Map<number, string>();
  private readonly records = inject(RecordApi);
  protected readonly toasts = inject(Toasts);
  constructor(readonly page: RecordView) {}

  filters(): Filter[] {
    return [{ key: 'note', word: t('timeline.notes', 'Notes'), glyph: 'note', kinds: ['note'] }, { key: 'change', word: t('timeline.changes', 'Changes'), glyph: 'history', kinds: ['change'] }];
  }
  narrow(): { glyph: Meaning; word: string } | undefined { return undefined; }
  writes(): Writing[] { return []; }
  lines(as: Reading): { next: Item[]; past: Item[] } { return { next: this.next().map(r => as.view(r, true)), past: (this.past() ?? []).map(r => as.view(r)) }; }
  offers(): Type<unknown> | undefined { return undefined; }
  async reads(past: Rec[]): Promise<void> {}
  deleted(i: Item) { return t('timeline.deleted_note', 'Deleted the note. It’s in the Recycle Bin.'); }

  said() { return { body: this.body().trim(), mentions: [...this.named].filter(([, name]) => this.body().includes('@' + name)).map(([id]) => id) }; }
  clear() { this.body.set(''); this.named.clear(); }
  async attach(files: FileList | null) {
    const object = this.page.object(), id = this.page.rec()!['id'], filed = () => this.page.tick.update(n => n + 1);
    for (const file of Array.from(files ?? [])) {
      try {
        const got = await this.records.addFile(object, id, file);
        this.toasts.show(t('composer.added', 'Added “{name}”', { name: brief(got.name) }), { undo: async () => { await this.records.removeFile(got.id); filed(); } });
        filed();
      } catch (e) { this.refused(e); }
    }
  }
  refused(e: unknown) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
}
