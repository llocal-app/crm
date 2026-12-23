import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Query, Rec, Totals, View, held } from '../api';

@Service()
export class ListApi {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  stallDays(object: string) { return Math.min(...(this.api.pipeline(object)?.stages ?? []).filter(s => s.category === 'open').map(s => s.stall_days ?? 14), 14); }
  bulk(object: string, ids: number[], change: { values?: Rec; delete?: boolean }) { return firstValueFrom(this.http.post<{ held?: string[] } | null>(`/api/records/${object}/bulk`, { ids, ...change })).then(r => held(r && { held: r.held?.join(' ') })); }
  board(object: string, q: Query, sums: string[], group: string, each = 20) { return firstValueFrom(this.http.get<Totals>(`/api/records/${object}`, this.api.params(object, q, { totals: sums.join(','), group, each: String(each) }))); }
  groups(object: string, q: Query, sums: string[], by: string, each = 20) { return firstValueFrom(this.http.get<Totals>(`/api/records/${object}`, this.api.params(object, q, { totals: sums.join(','), by, each: String(each) }))); }
  async keepColumns(view: number, columns: string[]) { await firstValueFrom(this.http.put(`/api/views/${view}/columns`, { columns })); this.api.catalog.reload(); }
  async saveView(object: string, view: Partial<View>) {
    const saved = await firstValueFrom(this.http.post<{ id: number }>(`/api/views/${object}`, view));
    this.api.catalog.reload();
    return saved.id;
  }
  async deleteView(id: number) { await firstValueFrom(this.http.delete(`/api/views/${id}`)); this.api.catalog.reload(); }
}
