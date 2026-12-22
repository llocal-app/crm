import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { ConvertOffer, Forecast, Need, Next, Path, Rec, Tag, held } from './base/api';

/** What only a record's or a sales screen's own parts ask of the server (a record's path, its moves and Convert, its tags, an entry changed or deleted, an account's domains, the forecast), kept out of the first screen's load. */
@Service()
export class SalesApi {
  private readonly http = inject(HttpClient);

  path(object: string, id: number) { return firstValueFrom(this.http.get<Path>(`/api/records/${object}/${id}/path`)); }
  next(object: string, id: number) { return firstValueFrom(this.http.get<Next>(`/api/records/${object}/${id}/next`)); }
  /** Moved, with the record as it now is; or not, with what the move needs. */
  move(object: string, id: number, stage: number, values: Rec = {}, was: Rec = {}) { return firstValueFrom(this.http.post<{ moved: boolean; record?: Rec; needs?: Need[]; held?: string }>(`/api/records/${object}/${id}/move`, { stage, values, was })).then(held); }
  score(id: number) { return firstValueFrom(this.http.get<{ score: number; rating: string; reasons: { name: string; points: number }[] }>(`/api/records/lead/${id}/score`)); }
  convertOffer(id: number) { return firstValueFrom(this.http.get<ConvertOffer>(`/api/leads/${id}/convert`)); }
  convert(id: number, how: Rec) { return firstValueFrom(this.http.post<Record<'account' | 'contact' | 'opportunity', { id: number; name: string } | null>>(`/api/leads/${id}/convert`, how)); }
  setDomains(account: number, domains: string[]) { return firstValueFrom(this.http.put<{ domains: string[] }>(`/api/accounts/${account}/domains`, { domains })); }
  /** A note, call or meeting written here: its words changed, or it deleted into the Recycle Bin. An agent's change undone. */
  changeActivity(id: number, values: { subject?: string; body?: string }) { return firstValueFrom(this.http.patch(`/api/activities/${id}`, values)); }
  deleteActivity(id: number) { return firstValueFrom(this.http.delete(`/api/activities/${id}`)); }
  undo(object: string, id: number, change: number) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}/${id}/history/${change}/undo`, {})); }
  tags(object: string, id: number) { return firstValueFrom(this.http.get<Tag[]>(`/api/records/${object}/${id}/tags`)); }
  tag(object: string, id: number, name: string) { return firstValueFrom(this.http.post<Tag[]>(`/api/records/${object}/${id}/tags`, { name })); }
  untag(object: string, id: number, name: string) { return firstValueFrom(this.http.delete<Tag[]>(`/api/records/${object}/${id}/tags/${encodeURIComponent(name)}`)); }
  tagNames(q: string) { return firstValueFrom(this.http.get<Tag[]>('/api/tags', { params: { q } })); }
  followers(object: string, id: number) { return firstValueFrom(this.http.get<{ id: number; name: string }[]>(`/api/records/${object}/${id}/followers`)); }

  forecast(q: Record<string, string>) { return firstValueFrom(this.http.get<Forecast>('/api/forecast', { params: q })); }
  /** A month's quota, or with null none. */
  quota(user_id: number, month_date: string, amount: number | null) { return firstValueFrom(this.http.put('/api/forecast/quotas', { user_id, month_date, amount })); }
  /** A manager's own figure for a person's month or quarter, or with null none. */
  call(user_id: number, start_date: string, months: number, amount: number | null) { return firstValueFrom(this.http.put('/api/forecast/calls', { user_id, start_date, months, amount })); }
}
