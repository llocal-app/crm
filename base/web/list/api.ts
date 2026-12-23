import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Query, Totals, View } from '../api';

@Service()
export class ListApi {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  groups(object: string, q: Query, sums: string[], by: string, each = 20) { return firstValueFrom(this.http.get<Totals>(`/api/records/${object}`, this.api.params(object, q, { totals: sums.join(','), by, each: String(each) }))); }
  async keepColumns(view: number, columns: string[]) { await firstValueFrom(this.http.put(`/api/views/${view}/columns`, { columns })); this.api.catalog.reload(); }
  async saveView(object: string, view: Partial<View>) {
    const saved = await firstValueFrom(this.http.post<{ id: number }>(`/api/views/${object}`, view));
    this.api.catalog.reload();
    return saved.id;
  }
  async deleteView(id: number) { await firstValueFrom(this.http.delete(`/api/views/${id}`)); this.api.catalog.reload(); }
}
