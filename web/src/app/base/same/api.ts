import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Field, Obj, Rec } from '../api';
import { t } from '../i18n';
import { Said, app } from '../manifest';
import { partOf } from '../parts';

declare module '../parts' {
  interface Places { same: SameKind }
}

export type How = 'email' | 'phone' | 'domain' | 'name' | 'company' | 'exact';
export type Does = 'merge' | 'ask' | 'warn' | 'block';
export interface SamePart { fields: string[]; labels?: string[]; how: How }
export interface SameRule {
  id: number; object: string; name: string; parts: SamePart[]; action: Does; sureness: number; survivor: 'older' | 'newer'; source?: string;
  is_active: boolean; is_standard: boolean; sentence: string; broken?: string; swept_at: string | null; guards: number; of: number; sweep?: { done: number; total: number };
}
export type RuleSpec = Pick<SameRule, 'object' | 'name' | 'parts' | 'action' | 'survivor' | 'is_active'> & { sureness?: number; source?: string };
export interface SameMatch { id: number; object: string; name: string; rule_id: number; rule: string; action: Does; sureness: number; fields: string[]; account?: string }
export interface SameFound { matches: SameMatch[]; blocked: boolean; account?: { id: number; name: string } }
export interface PairOf { id: number; records: [number, number]; rule_id: number; rule: string; sureness: number; fields: string[]; found_at: string }
export interface SameGroup { records: Rec[]; pairs: PairOf[] }
export interface Hanging { object: string; field?: string; label: string; count: number }
export interface MergeField { name: string; label: string; keep_value: unknown; lose_value: unknown; from: 'keep' | 'lose'; why: '' | 'empty' | 'recent' | 'source' | 'work'; keeps_both?: boolean }
export interface MergePlan { keep_id: number; lose_id: number; fields: MergeField[]; hangs: [Hanging[], Hanging[]] }
export interface PairDetail extends Omit<PairOf, 'records'> { records: [Rec, Rec]; plan: MergePlan }
export interface MergeLine {
  id: number; object: string; keep_id: number; keep_name: string; lose_id: number; lose_name: string; lose_added_at: string | null; 'lose_added_by.name': string | null; rule?: string;
  merged_by: number | null; 'merged_by.name': string | null; merged_at: string; undone_at: string | null; can_undo: boolean;
}
export interface Unmerged { moved_back: number; not_moved_back: number; threads_moved_back: number; survivor_unchanged_since: boolean }
export interface SameFigures { waiting: number; merged_by_people: number; merged_by_rules: number; kept_apart: number; month_started_at: string }

export interface SameKind {
  shown: string[];
  company: Record<string, string>;
  work: Said;
  workIn: Said;
  merges: { on: string[]; tip: Said; only: Said; why: Said };
}
export const own = () => partOf('same', '*')!;
export const ready = () => app.parts['same']?.();

export const hows: Record<How, { types: string[]; says: Said }> = {
  email: { types: ['email', 'text'], says: () => t('same.how_email', 'is the same address') },
  phone: { types: ['phone', 'text'], says: () => t('same.how_phone', 'is the same number') },
  domain: { types: ['url', 'email', 'text'], says: () => t('same.how_domain', 'is at the same domain') },
  name: { types: ['text', 'formula'], says: () => t('same.how_name', 'is the same name') },
  company: { types: ['text', 'formula'], says: () => t('same.how_company', 'is the same company name') },
  exact: { types: ['text', 'email', 'phone', 'url', 'picklist', 'lookup', 'number', 'date', 'auto_number'], says: () => t('same.how_exact', 'is the same') },
};

export const does: { value: Does; glyph: 'merge' | 'ask' | 'warns' | 'blocks'; says: Said; tip: Said }[] = [
  { value: 'merge', glyph: 'merge', says: () => t('same.does_merge', 'Merges by itself'), tip: () => own().merges.tip() },
  { value: 'ask', glyph: 'ask', says: () => t('same.does_ask', 'Asks a person'), tip: () => t('same.does_ask_tip', 'The pair waits in Duplicates for someone who may read both to say merge or not the same.') },
  { value: 'warn', glyph: 'warns', says: () => t('same.does_warn', 'Warns as they type'), tip: () => t('same.does_warn_tip', 'Whoever types the second one is shown the first under the field, and may save anyway.') },
  { value: 'block', glyph: 'blocks', says: () => t('same.does_block', 'Blocks the save'), tip: () => t('same.does_block_tip', 'The second one can’t be saved: the form says which record is already here.') },
];

export const comparable = (o: Obj, f: Field, how: How) =>
  (f.name === o.name_field && (how === 'name' || how === 'company')) || (!f.is_read_only && f.type !== 'formula' && hows[how].types.includes(f.type));

@Service()
export class Same {
  private readonly http = inject(HttpClient);

  rules() { return firstValueFrom(this.http.get<{ rules: SameRule[] }>('/api/same/rules')).then(r => r.rules); }
  saveRule(id: number | undefined, spec: RuleSpec) { return firstValueFrom(id ? this.http.put<SameRule>(`/api/same/rules/${id}`, spec) : this.http.post<SameRule>('/api/same/rules', spec)); }
  removeRule(id: number) { return firstValueFrom(this.http.delete(`/api/same/rules/${id}`)); }
  check(object: string, values: Record<string, string>, except?: number) { return firstValueFrom(this.http.get<SameFound>(`/api/same/check/${object}`, { params: { ...values, ...(except ? { except } : {}) } })); }
  queue(object = '') { return firstValueFrom(this.http.get<{ groups: SameGroup[]; next?: number }>('/api/same/pairs', { params: { limit: 100, ...(object ? { object } : {}) } })).then(q => q.groups); }
  pair(id: number) { return firstValueFrom(this.http.get<PairDetail>(`/api/same/pairs/${id}`)); }
  apart(id: number) { return firstValueFrom(this.http.post(`/api/same/pairs/${id}/apart`, {})); }
  plan(object: string, a: number, b: number) { return firstValueFrom(this.http.get<MergePlan>(`/api/same/plan/${object}`, { params: { ids: `${a},${b}` } })); }
  merge(object: string, keep: number, lose: number, values: Rec) { return firstValueFrom(this.http.post<{ merge_id: number; keep_id: number }>('/api/same/merge', { object, keep_id: keep, lose_id: lose, values })); }
  merges(record: number) { return firstValueFrom(this.http.get<{ merges: MergeLine[] }>('/api/same/merges', { params: { record } })).then(m => m.merges); }
  undo(id: number) { return firstValueFrom(this.http.post<Unmerged>(`/api/same/merges/${id}/undo`, {})); }
  figures() { return firstValueFrom(this.http.get<SameFigures>('/api/same/figures')); }
}
