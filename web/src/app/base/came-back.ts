import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { refusal } from './api';

/** What was refused on the way back from another site, by the code its link carries. */
export const whyRefused = (http: HttpClient, code: string) =>
  firstValueFrom(http.get(`/api/refused/${encodeURIComponent(code)}`)).then(() => '', e => refusal(e).lines.map(l => l.text).join(' '));
