import { Signal, Type, WritableSignal, inject } from '@angular/core';
import type { Params } from '@angular/router';
import { Api, Field, Rec } from '../api';
import { called } from '../format';
import { t } from '../i18n';
import { summary } from '../list/table';
import { app } from '../manifest';
import type { Meaning } from '../marks/marks';
import { partOf } from '../parts';
import { Shell } from '../shell/shell';
import { TalkKind } from '../talk/kind';
import type { Next, NextAct, RelatedList } from './api';

declare module '../parts' {
  interface Places { record: new (page: RecordView) => RecordKind; row: (c: Rec, api: Api, l: List) => Row }
}

export const sentence = (s: unknown) => String(s ?? '').split(' ').map((w, i) => (i && /^[A-Z][a-z]+$/.test(w) ? w.toLowerCase() : w)).join(' ');

export interface AboutView { object: Signal<string>; rec: Signal<Rec | undefined>; related: Signal<RelatedList[] | undefined>; may: Signal<boolean>; load(): void }

export interface List {
  key: string; object: string; field: string; label: string; count: number; records: Rec[]; add?: string; sum?: number; all?: boolean; of?: Rec;
  fold?: { word: string; count: number; records: Rec[] }; none?: { word: string; act: string }; part?: Type<unknown>; foot?: Type<unknown>;
}
export interface Row {
  link: (string | number)[]; title: string; face?: string; tile?: string; meta?: string; stage?: { n: ReturnType<Api['dashes']>; word: string; day?: string }; end?: string; value?: Field;
  hidden?: boolean; role?: { word: string; about: string }; status?: { tone: string; word: string }; reach?: { href: string; glyph: Meaning; label: string; about: string }[]; lit?: boolean;
}

export class AboutKind<V extends AboutView = AboutView> {
  protected readonly api = inject(Api);
  private readonly shell = inject(Shell);
  readonly facts?: Type<unknown>;
  constructor(readonly page: V) {}

  word(value: unknown) { return sentence(value); }
  spark(field: string): Type<unknown> | undefined { return undefined; }

  list(l: RelatedList): List | undefined { return { key: l.object + l.field, object: l.object, field: l.field, label: sentence(l.label), count: l.count, records: [...l.records] }; }
  lists(related: RelatedList[]): List[] {
    const out: List[] = [];
    for (const got of related) {
      const l = this.list(got), same = l && out.find(x => x.object === l.object);
      if (same) { same.count += l.count; same.records.push(...l.records.filter(r => !same.records.some(x => x['id'] === r['id']))); } else if (l) out.push(l);
    }
    return out;
  }

  row(l: List, c: Rec): Row {
    const own = partOf('row', l.object);
    if (own) return own(c, this.api, l);
    const o = this.api.object(l.object)!, sum = summary(this.api, o);
    const columns = (o.views?.find(v => v.scope === 'all')?.columns ?? []).flatMap(n => o.fields.filter(f => f.name === n && n !== l.field));
    const told = sum.name?.type === 'auto_number' ? columns.find(f => f.type === 'text') : undefined, lead = told ?? sum.name ?? columns.find(f => f.type === 'lookup');
    const others = columns.filter(f => f !== lead && !f.name.startsWith('owner_') && f.name !== 'priority' && c[f.name] != null && c[f.name] !== '' && c[f.name] !== false);
    const value = others.find(f => ['currency', 'stage', 'date', 'datetime', 'picklist'].includes(this.api.kind(f)));
    const meta = others.filter(f => f !== value && ['text', 'picklist', 'lookup', 'auto_number'].includes(this.api.kind(f))).slice(0, 2)
      .map(f => (f.type === 'lookup' ? c[f.name + '.name'] : f.type === 'auto_number' ? called(c[f.name]) : this.word(f.values?.find(v => v.value === c[f.name])?.label ?? c[f.name]))).filter(Boolean).join(' · ');
    const title = lead ? String((lead.type === 'lookup' ? c[lead.name + '.name'] : c[lead.name]) ?? '') : '';
    return { link: ['/o', l.object, c['id']], title, meta, value, face: app.objects[l.object]?.person || (lead?.type === 'lookup' && (lead.lookup === 'user' || app.objects[lead.lookup!]?.person)) ? title : undefined };
  }

  add(l: List): unknown {
    const o = this.page.object(), r = this.page.rec()!;
    return this.shell.new(l.object, { [l.field]: r['id'], [l.field + '.name']: r[this.api.object(o)!.name_field ?? 'name'], [l.field + '.object']: o }, true);
  }
}

export interface Act { key: string; word: string; short?: string; name?: string; glyph?: Meaning; href?: string; link?: (string | number)[]; run?: (from: HTMLElement) => void; filled: boolean; about?: string }
export interface Way { href: string; glyph: Meaning; word: string; label: string; long: string; short: string; title: string; run?: () => void }
export interface Doing { glyph: Meaning; word: string; at?: 'first' | 'last'; phone?: boolean; href?: string; link?: string[]; query?: Params; run?: () => void; on?: boolean }

export interface RecordView extends AboutView {
  title: Signal<string>;
  ended: Signal<boolean>;
  next: Signal<Next | undefined>;
  acts: Signal<Act[]>;
  tick: WritableSignal<number>;
  writing: WritableSignal<string>;
  replying: WritableSignal<boolean>;
  sum: WritableSignal<number | undefined>;
  took(rec: Rec | void): void;
  wrote(): void;
  details(): void;
}

export class RecordKind extends AboutKind<RecordView> {
  readonly talk: TalkKind = new TalkKind(this.page);
  readonly leads: boolean = true;
  readonly head?: Type<unknown>;
  readonly day?: Type<unknown>;
  readonly total?: Type<unknown>;
  readonly under?: Type<unknown>;
  readonly above?: Type<unknown>;
  readonly side?: Type<unknown>;
  readonly foot?: Type<unknown>;
  readonly along?: Type<unknown>;

  read(id: number): Promise<Rec> { return this.api.get(this.page.object(), id); }
  async load(rec: Rec): Promise<(() => void) | void> {}

  protected saying(names: string[]) {
    return names.flatMap(name => {
      const f = this.api.field(this.page.object(), name), v = this.page.rec()?.[name], label = f?.values?.find(x => x.value === v)?.label;
      return !f || v == null || v === '' ? [] : [label ? sentence(label) : String(v)];
    });
  }
  quiet(): { fields: string[]; text: string } {
    const s = summary(this.api, this.api.object(this.page.object())!);
    const fields = s.sub || s.name?.type === 'auto_number' ? [] : s.rest.filter(f => ['text', 'picklist'].includes(this.api.kind(f))).slice(0, 2).map(f => f.name);
    return { fields, text: this.saying(fields).join(' · ') };
  }
  known(): string[] { return []; }
  reach(): Way[] { return []; }
  stalls(span: string, days: number) { return t('record.stalls', 'Nobody has touched it for {span}. At this stage it stalls after {n, plural, one {# day} other {# days}}.', { span, n: days }); }

  due(): Act | undefined { return undefined; }
  step(act: NextAct): Omit<Act, 'key' | 'filled'> | undefined { return undefined; }
  also(acts: Act[]): Act[] { return acts; }
  beside(): Doing[] { return []; }
  menu(): Doing[] { return []; }
  busy() { return false; }

  handing(): void {}
  hand(): ((owner: number) => Promise<unknown>) | undefined { return undefined; }
}
