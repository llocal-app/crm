import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { Hit } from './api';

export const namesLike = (http: HttpClient, object: string, q: string) =>
  firstValueFrom(http.get<{ records: Hit[] }>('/api/search', { params: { q, object, names: '1' } })).then(found => found.records);
