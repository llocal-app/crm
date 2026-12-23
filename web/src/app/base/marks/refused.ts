import { HttpClient } from '@angular/common/http';
import { Component, computed, inject, input, output, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Toasts } from '../../ui';
import { Api, Refusal, refusal } from '../api';
import { t } from '../i18n';
import { Late } from './marks';

/** What was refused, of which flow, how to try it again, and how to save the flow meanwhile without the step that asks. */
export interface Asks { of: Refusal; flow: number; again: () => void; hold?: () => Promise<number> }

// What was refused. Where an Admin alone allows it, an Admin does on the spot, and anyone else asks them to.
@Component({
  selector: 'app-refused',
  imports: [Late],
  host: { role: 'alert', style: 'display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px' },
  template: `@if (text()) {<app-late style="min-width:0;white-space:normal">{{ text() }}</app-late>}
    @if (of().ask) {
      @if (asked()) {<span class="meta">{{ t('ask.asked', 'The Admins have been asked') }}</span>}
      @else if (theirs()) {<button type="button" class="btn sm" [disabled]="busy()" (click)="allow()">{{ t('ask.allow', 'Allow it') }}</button>}
      @else {<button type="button" class="btn sm" [disabled]="busy()" (click)="send()">{{ t('ask.admin', 'Ask an Admin') }}</button>}
    }`,
})
export class Refused {
  readonly of = input.required<Refusal>();
  readonly flow = input(0);
  readonly hold = input<() => Promise<number>>();
  readonly allowed = output();
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly asked = signal(false);
  protected readonly busy = signal(false);
  protected readonly text = computed(() => this.of().lines.map(l => l.text).join(' '));
  protected readonly theirs = computed(() => !['flow', 'places'].includes(this.of().ask!) && !!this.api.cat()?.me.is_admin);

  protected send() {
    return this.does(async () => {
      const hold = this.hold(), flow = hold ? await hold() : this.flow();
      if (hold && !flow) return;
      await firstValueFrom(this.http.post('/api/asks', { ask: this.of().ask, flow }));
      this.asked.set(true);
      if (hold) this.toasts.show(t('ask.held', 'The Admins have been asked. The flow is saved, and passes that step over until they answer.'));
    });
  }
  protected allow() {
    return this.does(async () => {
      for (const address of this.of().ask!.split(',')) await firstValueFrom(this.http.post('/api/setup/mail/outside', { address }));
      this.allowed.emit();
    });
  }
  private async does(what: () => Promise<void>) {
    this.busy.set(true);
    await what().catch(e => this.toasts.show(refusal(e).lines[0].text));
    this.busy.set(false);
  }
}
