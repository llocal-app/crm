import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Share, Standing } from '../api';

export interface Someone { whom: string; name: string }
export interface Offer { with: string; label: string; who: Someone[] }
export interface Offers { audiences: Offer[]; to_all: boolean }

@Service()
export class SharingApi {
  private readonly http = inject(HttpClient);
  offers(kind: string) { return firstValueFrom(this.http.get<Offers>('/api/audiences', { params: { kind } })); }
  read(kind: string, id: number) { return firstValueFrom(this.http.get<Standing>(`/api/shared/${kind}/${id}`)); }
  keep(kind: string, id: number, to: { shared?: Share[]; owner_id?: number }) { return firstValueFrom(this.http.put<Standing & { out_of_sight?: boolean }>(`/api/shared/${kind}/${id}`, to)); }
  star(kind: string, id: number, on: boolean) { return firstValueFrom(on ? this.http.post(`/api/shared/${kind}/${id}/star`, {}) : this.http.delete(`/api/shared/${kind}/${id}/star`)); }
}
