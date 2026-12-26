import { Type, computed, effect, inject, signal, untracked } from '@angular/core';
import { Toasts } from '../../ui';
import { Api, Rec, refusal } from '../api';
import { Doc, blank } from '../editor/doc';
import { draft, draftOf, drafted, undraft } from '../editor/draft';
import { brief } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import type { Meaning } from '../marks/marks';
import { Audience, Reaction, RecordApi } from '../record/api';
import type { RecordView } from '../record/kind';

export interface Item {
  face?: string; key: string; id: number; kind: string; glyph: Meaning; title: string; time: string; agent?: boolean; tail?: string; quiet?: string; overdue?: boolean; subject?: string;
  body?: { text: string; at?: boolean; href?: string; path?: string }[]; by?: string; who?: string; meta?: string[]; via?: { id: number; object: string; name: string }; again?: boolean;
  link?: (string | number)[]; label?: string; old?: string; now?: string; stages?: [number, number]; undo?: boolean; bond?: { did: string; app: string }; fresh?: boolean; own?: boolean; words?: string; sort?: string; whole?: boolean; internal?: boolean; doc?: Doc; audience?: Audience; edited?: boolean; reactions?: Reaction[];
  files?: { name: string; url?: string }[]; tick?: () => Promise<unknown>; done?: boolean; part?: Type<unknown>; more?: Type<unknown>; beside?: Type<unknown>; of?: unknown; replies?: Item[]; gone?: boolean;
}
export interface Reading { view(r: Rec, next?: boolean): Item; fresh(r: Rec): boolean }
export interface Filter { key: string; word: string; glyph: Meaning; kinds: string[] }
export interface Writing { key: string; act: string; word: string; glyph: Meaning; part: Type<unknown> }

export const keyOf = (r: Rec) => `${r['kind']}${r['id']}`;
export const withReplies = (all: Rec[]): Rec[] => all.flatMap(r => [r, ...((r['replies'] as Rec[] | undefined) ?? [])]);

export const who = (name: string | null, id: number | null, me?: number) => (id != null && id === me ? t('timeline.you', 'You') : (name ?? ''));

export class TalkKind {
  readonly hears: string[] = ['*', 'activity'];
  readonly next = signal<Rec[]>([]);
  readonly past = signal<Rec[] | undefined>(undefined);
  readonly body = signal<Doc | undefined>(undefined);
  readonly audience = signal<Audience | undefined>(undefined);
  /** The linked apps it may be said in too, on what is linked to the record there, each by what this app calls doing so. */
  readonly beyond = signal<{ app: string; word: string }[]>([]);
  readonly passes = signal<{ app: string; word: string } | undefined>(undefined);
  readonly oldest = signal(this.stored() ?? this.oldestFirst);
  readonly fold: number = 220;
  readonly faces: boolean = false;
  readonly tabs: boolean = false;
  readonly replies: boolean = false;
  putting?: (files: File[]) => void;
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  protected readonly toasts = inject(Toasts);
  private readonly key = computed(() => draftOf(this.api, this.page.object(), this.page.rec()?.['id'], 'note'));
  constructor(readonly page: RecordView) {
    effect(() => { const kept = drafted(this.key()); untracked(() => { this.body.set(kept?.doc); this.audience.set(kept?.audience); }); });
  }

  filters(): Filter[] {
    return [{ key: 'note', word: t('timeline.notes', 'Notes'), glyph: 'note', kinds: ['note'] }, { key: 'change', word: t('timeline.changes', 'Changes'), glyph: 'history', kinds: ['change'] }];
  }
  narrow(): { glyph: Meaning; word: string } | undefined { return undefined; }
  writes(): Writing[] { return []; }
  lines(as: Reading): { next: Item[]; past: Item[] } { return { next: this.next().map(r => as.view(r, true)), past: (this.past() ?? []).map(r => as.view(r)) }; }
  offers(): Type<unknown> | undefined { return undefined; }
  async reads(past: Rec[]): Promise<void> {}
  words() { return { one: t('composer.k_note', 'Note'), write: t('composer.note', 'Write a note'), add: t('composer.add_note', 'Add note'), hint: t('composer.note_hint', 'Write a note. @ names a colleague') }; }
  deleted(i: Item) { return t('timeline.deleted_note', 'Deleted the note. It’s in the Recycle Bin.'); }

  protected get oldestFirst() { return false; }
  private stored() { const kept = globalThis.localStorage?.getItem(`${app.id}.oldest`); return kept ? kept === 'true' : undefined; }
  turn() { this.oldest.set(!this.oldest()); localStorage.setItem(`${app.id}.oldest`, String(this.oldest())); }

  typed(doc: Doc) { this.body.set(doc); this.keep(); }
  keepTo(audience?: Audience, passes?: { app: string; word: string }) { this.audience.set(audience); this.passes.set(passes); this.keep(); }
  private keep() { const doc = this.body(); if (blank(doc)) undraft(this.key()); else draft(this.key(), { doc: doc!, audience: this.audience() }); }
  said(): Rec { return { body: blank(this.body()) ? '' : this.body(), ...(this.audience() ? { audience: this.audience()!.key } : {}), ...(this.passes() ? { passes: this.passes()!.app } : {}) }; }
  clear() { this.body.set(undefined); undraft(this.key()); this.audience.set(undefined); this.passes.set(undefined); }
  async attach(files: FileList | null) {
    if (this.putting) return this.putting(Array.from(files ?? []));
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
