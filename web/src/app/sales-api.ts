import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Need, Page, Rec, held } from './base/api';

export interface QuoteVersion { n: number; amount: number | null; expiration_date?: string; sent_at: string; viewed_at?: string; views: number; questions: number; answer?: 'accepted' | 'declined'; answered_at?: string; answered_by?: string; answered_from?: string; reason?: string; withdrawn_at?: string; newest: boolean; expired: boolean }
export interface QuoteLife { versions: QuoteVersion[]; changed: boolean }
export interface Match { id: number; object: string; name: string; account?: string; why: string }
export interface ConvertOffer { lead: Rec; accounts: Match[]; contacts: Match[]; account: Rec; opportunity: Rec }
export interface Listed { records: Rec[]; count: number; sums?: Record<string, number | null> }
export interface AccountSummary {
  account: Rec; people?: Listed; related_people?: Listed; opportunities?: Listed; closed?: Listed; cases?: Listed; children?: Listed; hidden: string[]; domains?: string[];
  family?: { accounts: { id: number; name: string; parent_id: number | null }[]; open?: { count: number; sums: Record<string, number | null> } } | null;
}
export interface Figure { count: number; amount?: number }
export type Figures = Record<'closed' | 'commit' | 'best_case' | 'pipeline' | 'omitted', Figure>;
export interface Forecast {
  start: string; end: string; months: number; hidden: string[]; figures: Figures; quota: number | null; deals: Rec[];
  expected?: number; called: boolean;
  people: { id: number; name: string; figures: Figures; quota: number | null; quotas: Record<string, number>; call: { amount: number; called_by: number; 'called_by.name': string; called_at: string } | null }[];
}
export interface Attendee { endpoint_id: number; address: string; name: string; person_id: number | null; user_id: number | null; response: string }

@Service()
export class SalesApi {
  private readonly http = inject(HttpClient);

  score(id: number) { return firstValueFrom(this.http.get<{ score: number; rating: string; reasons: { name: string; points: number }[] }>(`/api/records/lead/${id}/score`)); }
  convertOffer(id: number) { return firstValueFrom(this.http.get<ConvertOffer>(`/api/leads/${id}/convert`)); }
  convert(id: number, how: Rec) { return firstValueFrom(this.http.post<Record<'account' | 'contact' | 'opportunity', { id: number; name: string } | null>>(`/api/leads/${id}/convert`, how)); }
  setDomains(account: number, domains: string[]) { return firstValueFrom(this.http.put<{ domains: string[] }>(`/api/accounts/${account}/domains`, { domains })); }

  forecast(q: Record<string, string>) { return firstValueFrom(this.http.get<Forecast>('/api/forecast', { params: q })); }
  /** A month's quota, or with null none. */
  quota(user_id: number, month_date: string, amount: number | null) { return firstValueFrom(this.http.put('/api/forecast/quotas', { user_id, month_date, amount })); }
  /** A manager's own figure for a person's month or quarter, or with null none. */
  call(user_id: number, start_date: string, months: number, amount: number | null) { return firstValueFrom(this.http.put('/api/forecast/calls', { user_id, start_date, months, amount })); }

  account(id: number) { return firstValueFrom(this.http.get<AccountSummary>(`/api/accounts/${id}/summary`)); }
  addLines(object: 'opportunity' | 'quote', id: number, lines: Rec[]) { return firstValueFrom(this.http.post<Rec>(`/api/${object === 'quote' ? 'quotes' : 'opportunities'}/${id}/products`, { lines })).then(held); }
  quoteLink(id: number) { return firstValueFrom(this.http.post<{ url: string; version: number; expiration_date: string | null }>(`/api/quotes/${id}/link`, {})); }
  quoteLife(id: number) { return firstValueFrom(this.http.get<QuoteLife>(`/api/quotes/${id}/life`)); }
  quoteWon(id: number) { return firstValueFrom(this.http.post<{ moved: boolean; record?: Rec; needs?: Need[]; held?: string }>(`/api/quotes/${id}/won`, {})).then(held); }
  withdrawQuote(id: number) { return firstValueFrom(this.http.post<void>(`/api/quotes/${id}/withdraw`, {})); }
  makeQuote(opportunity: number) { return firstValueFrom(this.http.post<{ quote: Rec }>(`/api/opportunities/${opportunity}/quote`, {})); }
  tasks(view: string, whose: string, after?: string) { return firstValueFrom(this.http.get<Page & { done?: number; total?: number }>('/api/tasks', { params: { view, whose, ...(after ? { after } : {}) } })); }
  addTask(values: Rec) { return firstValueFrom(this.http.post<Rec>('/api/tasks', values)); }
  complete(id: number) { return firstValueFrom(this.http.post<Rec>(`/api/tasks/${id}/complete`, {})); }
  calendar(view: string, date: string, whose: string) { return firstValueFrom(this.http.get<Page>('/api/calendar', { params: { view, date, whose } })); }
  attendees(event: number) { return firstValueFrom(this.http.get<Attendee[]>(`/api/events/${event}/attendees`)); }
}
