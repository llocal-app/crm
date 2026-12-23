import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

export interface Servers { by: 'password' | 'google' | 'microsoft' | 'forwarded' | 'ask'; name?: string; imap: string; smtp: string; page?: string; user?: string }
export interface SendsAs { address: string; name: string; is_default: boolean; own_server?: boolean; error?: string }

@Service()
export class PasswordApi {
  private readonly http = inject(HttpClient);
  servers(address: string) { return firstValueFrom(this.http.post<Servers>('/api/connections/servers', { address })); }
  connect(mailbox: string, team: number | undefined, address: string, user: string, password: string, imap: string, smtp: string) {
    return firstValueFrom(this.http.post<{ id: number }>('/api/connections/password', { mailbox, team_id: team ?? null, address, user, password, imap, smtp }));
  }
  allow(on: boolean) { return firstValueFrom(this.http.put('/api/setup/connections/passwords', { on })); }
  writeAs(mailbox: number, address: string, name: string, smtp: string, user: string, password: string) { return firstValueFrom(this.http.post(`/api/mailboxes/${mailbox}/addresses`, { address, name, smtp, user, password })); }
  writeFirst(mailbox: number, address: string) { return firstValueFrom(this.http.put(`/api/mailboxes/${mailbox}/addresses/${encodeURIComponent(address)}/first`, null)); }
  writeAsNoMore(mailbox: number, address: string) { return firstValueFrom(this.http.delete(`/api/mailboxes/${mailbox}/addresses/${encodeURIComponent(address)}`)); }
}
