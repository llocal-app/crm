import { HttpClient } from '@angular/common/http';
import { Injector, Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Need, Rec, Stage, Tag, held } from '../api';
import { Toasts } from '../../ui';
import type { Around, Person } from '../editor/editor';
import { t } from '../i18n';
import type { Said } from '../pictures/shrink';
import { sent } from './sent';

export interface Step extends Stage { days: number; is_current: boolean; needs: Need[] }
export interface Path { pipeline?: { id: number; name: string }; stage_id?: number; stages?: Step[] }
export interface NextAct { kind: string; label: string; stage_id?: number; stage?: string; needs?: Need[]; can_run: boolean }
export interface Next { act: NextAct | null; overdue: Rec | null; next_task: Rec | null; next_step: string | null }
export interface Past { id: number; app?: string; event: string; field?: string; label?: string; old_value: any; new_value: any; changed_at: string; changed_by?: number | null; 'changed_by.name': string | null; through?: string }
export interface Timeline { next: Rec[]; past: Rec[]; after?: string }
export interface FileInfo { id: number; record_id: number; name: string; size: number; media_type: string; created_at: string; 'created_by.name': string | null; is_inline: boolean; picture?: { width: number; height: number; moves?: boolean } }
export interface Reader extends Person { reads: boolean }
export interface Present { id: number; name: string; typing: string }
export interface Audience { key: string; name: string }
export interface Reaction { emoji: string; people: { id: number; name: string }[] }
export interface RelatedList { object: string; field: string; label: string; count: number; records: Rec[] }
export interface FlowToRun { id: number; name: string; inputs?: { name: string; label: string; kind: 'text' | 'number' | 'date' | 'yes' | 'choice'; choices?: string[]; needed?: boolean }[] }
export interface Ran { started: number; run_ids: number[]; skipped: { record_id: number; why: 'gone' | 'waits' | 'unmet' | 'ran' }[]; url: string }

/** What goes in one request: anything larger is sent in pieces. */
export const whole = 8 << 20;

@Service()
export class RecordApi {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  private readonly injector = inject(Injector);
  private readonly toasts = inject(Toasts);

  take(object: string, id: number) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}/${id}/take`, {})); }
  path(object: string, id: number) { return firstValueFrom(this.http.get<Path>(`/api/records/${object}/${id}/path`)); }
  next(object: string, id: number) { return firstValueFrom(this.http.get<Next>(`/api/records/${object}/${id}/next`)); }
  move(object: string, id: number, stage: number, values: Rec = {}, was: Rec = {}) { return firstValueFrom(this.http.post<{ moved: boolean; record?: Rec; needs?: Need[]; held?: string }>(`/api/records/${object}/${id}/move`, { stage, values, was })).then(held); }
  changeActivity(id: number, values: Rec) { return firstValueFrom(this.http.patch(`/api/activities/${id}`, values)); }
  deleteActivity(id: number) { return firstValueFrom(this.http.delete(`/api/activities/${id}`)); }
  undo(object: string, id: number, change: number) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}/${id}/history/${change}/undo`, {})); }
  tags(object: string, id: number) { return firstValueFrom(this.http.get<Tag[]>(`/api/records/${object}/${id}/tags`)); }
  tag(object: string, id: number, name: string) { return firstValueFrom(this.http.post<Tag[]>(`/api/records/${object}/${id}/tags`, { name })); }
  untag(object: string, id: number, name: string) { return firstValueFrom(this.http.delete<Tag[]>(`/api/records/${object}/${id}/tags/${encodeURIComponent(name)}`)); }
  tagNames(q: string) { return firstValueFrom(this.http.get<Tag[]>('/api/tags', { params: { q } })); }
  followers(object: string, id: number) { return firstValueFrom(this.http.get<{ id: number; name: string }[]>(`/api/records/${object}/${id}/followers`)); }
  timeline(object: string, id: number, kinds: string[] = [], after = '', own = false) { return firstValueFrom(this.http.get<Timeline>(`/api/records/${object}/${id}/timeline`, { params: { ...(kinds.length ? { kind: kinds.join(',') } : {}), ...(after ? { after } : {}), ...(own ? { own: 'true' } : {}), limit: '20' } })); }
  log(object: string, id: number, activity: Rec) { return firstValueFrom(this.http.post<{ id: number; task_id?: number }>(`/api/records/${object}/${id}/activities`, activity)); }
  react(id: number, emoji: string, on: boolean) { return firstValueFrom(on ? this.http.post(`/api/activities/${id}/reactions`, { emoji }) : this.http.delete(`/api/activities/${id}/reactions/${encodeURIComponent(emoji)}`)); }
  audiences(object: string, id: number) { return firstValueFrom(this.http.get<Audience[]>(`/api/records/${object}/${id}/audiences`)); }
  readers(object: string, id: number) { return this.toName(object, id).then(all => all.filter(r => !r.team)); }
  private toName(object: string, id: number, audience = '') { return firstValueFrom(this.http.get<Reader[]>(`/api/records/${object}/${id}/readers`, { params: audience ? { audience } : {} })); }
  around(object: string, id: number, audience = ''): Around {
    return {
      put: async (given, whole, tell) => {
        const { file, said, unread } = await (await import('../pictures/shrink')).ready(given, whole), got = await this.addFile(object, id, file, true, said, tell);
        if (unread) this.toasts.show(t('picture.unread', 'This browser can’t open {name}, so it goes as it is, with where and when it was taken.', { name: file.name }));
        return { file: got.id, name: got.name, shown: /^(image|video)\//.test(got.media_type) && got.is_inline, picture: got.picture, spared: given.size - file.size };
      },
      people: async () => (await this.toName(object, id, audience)).filter(p => p.reads && (p.team || p.id !== this.api.me()?.id)),
    };
  }
  files(object: string, id: number) { return firstValueFrom(this.http.get<FileInfo[]>(`/api/records/${object}/${id}/files`)); }
  addFile(object: string, id: number, file: File, draft = false, picture?: Said, tell?: (part: number) => void): Promise<FileInfo> {
    if (file.size > whole) return import('./send').then(m => this.injector.get(m.Sending).send(object, id, file, draft, picture, tell));
    const both = new FormData();
    both.append('picture', JSON.stringify(picture));
    both.append('file', file);
    if (tell) return sent(`/api/records/${object}/${id}/files?${new URLSearchParams({ name: file.name, ...(draft ? { draft: 'true' } : {}) })}`, picture ? both : file, tell);
    return firstValueFrom(this.http.post<FileInfo>(`/api/records/${object}/${id}/files`, picture ? both : file, { params: { name: file.name, ...(draft ? { draft: 'true' } : {}) } }));
  }
  present(object: string, id: number) { return firstValueFrom(this.http.get<Present[]>(`/api/records/${object}/${id}/presence`)); }
  here(object: string, id: number, typing = '') { return firstValueFrom(this.http.post(`/api/records/${object}/${id}/presence?page=${this.api.page}`, { typing })); }
  left(object: string, id: number) { return firstValueFrom(this.http.delete(`/api/records/${object}/${id}/presence?page=${this.api.page}`)); }
  removeFile(id: number) { return firstValueFrom(this.http.delete(`/api/files/${id}`)); }
  history(object: string, id: number) { return firstValueFrom(this.http.get<Past[]>(`/api/records/${object}/${id}/history`)); }
  related(object: string, id: number) { return firstValueFrom(this.http.get<RelatedList[]>(`/api/records/${object}/${id}/related`)); }
  following(object: string, id: number) { return firstValueFrom(this.http.get<{ following: boolean }>(`/api/records/${object}/${id}/follow`)); }
  followed(object: string, id: number, person: number, on: boolean) { const at = `/api/records/${object}/${id}/followers/${person}`; return firstValueFrom(on ? this.http.post(at, {}) : this.http.delete(at)); }
  follow(object: string, id: number, on: boolean) { return firstValueFrom(on ? this.http.post(`/api/records/${object}/${id}/follow`, {}) : this.http.delete(`/api/records/${object}/${id}/follow`)); }
  bin() { return firstValueFrom(this.http.get<Rec[]>('/api/bin')); }
  activityBin() { return firstValueFrom(this.http.get<Rec[]>('/api/activities/bin')); }
  restoreActivity(id: number) { return firstValueFrom(this.http.post(`/api/activities/${id}/restore`, {})); }
  flowsToRun(object: string, record?: number) { return firstValueFrom(this.http.get<{ flows: FlowToRun[] }>(`/api/records/${object}/flows`, { params: record ? { record } : {} })).then(r => r.flows); }
  runFlow(flow: number, ids: number[], inputs?: Record<string, unknown>) { return firstValueFrom(this.http.post<Ran>(`/api/setup/flows/${flow}/run`, { record_ids: ids, inputs })); }
}
