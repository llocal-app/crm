import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

// Company data, filled in by the person's own AI agent: each run with what it did, a record's
// values that came from it, and the acts on them. Kept out of the first screen's load.

export type LineState = 'filled' | 'skipped' | 'unsure';
export interface CompanyMatch { name: string; values: Record<string, unknown>; domains?: string[]; sources?: string[] }
export interface RunValue { id: number; field: string; value: unknown; 'value.name'?: string; old_value: unknown; state: 'in' | 'undone' | 'changed'; at: string }
export interface RunLine {
  id: number; object: string; record_id: number; name: string; company?: string; state: LineState; reason?: string; kept: string[]; values: RunValue[];
  domains: { domain: string; is_there: boolean }[]; sources: string[]; matches?: CompanyMatch[]; looked_at: string; 'decided_by.name'?: string; decided_at?: string;
  may_change: boolean; can_undo: boolean;
}
export interface Run {
  id: number; user_id: number; 'user_id.name': string | null; through: string | null; asked: string; planned: number | null; started_at: string; worked_at: string; is_working: boolean;
  counts: Record<LineState, number>; lines?: RunLine[];
}
export interface AgentValue { field: string; value_id: number; line_id: number; run: number; through: string | null; 'user_id.name': string | null; at: string; sources: string[]; 'decided_by.name'?: string }
export interface Undone { undone: number; left: number; run: number }

@Service()
export class EnrichApi {
  private readonly http = inject(HttpClient);

  runs() { return firstValueFrom(this.http.get<Run[]>('/api/enrich/runs')); }
  run(id: number) { return firstValueFrom(this.http.get<Run>(`/api/enrich/runs/${id}`)); }
  undoRun(id: number) { return firstValueFrom(this.http.post<Undone>(`/api/enrich/runs/${id}/undo`, {})); }
  undoLine(id: number) { return firstValueFrom(this.http.post<Undone>(`/api/enrich/lines/${id}/undo`, {})); }
  undoValue(id: number) { return firstValueFrom(this.http.post(`/api/enrich/values/${id}/undo`, {})); }
  take(line: number, match: number) { return firstValueFrom(this.http.post(`/api/enrich/lines/${line}/take`, { match })); }
  reject(line: number) { return firstValueFrom(this.http.post(`/api/enrich/lines/${line}/reject`, {})); }
  filled(object: string, id: number) { return firstValueFrom(this.http.get<AgentValue[]>(`/api/records/${object}/${id}/filled`)); }
}

/** A page's address as a person reads it: its host and path, without the scheme. The server takes only http and https addresses. */
export const pageName = (url: string) => {
  const u = new URL(url);
  return (u.host + u.pathname).replace(/\/$/, '');
};
