import { Component, inject, input, output, signal } from '@angular/core';
import { refusal } from '../api';
import { t } from '../i18n';
import { Add, Glyph, Info, Late } from '../marks/marks';
import { Secret } from '../marks/secret';
import { SetupApi, Webhook } from './api';

/** The headers an address is sent. A value is typed once and never comes back: only its name does. */
@Component({
  selector: 'app-call-headers',
  imports: [Add, Glyph, Info, Late, Secret],
  styles: `
    :host { display: grid; gap: 6px; }
    .ch-l { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; }
    .chip { display: inline-flex; align-items: center; gap: 6px; }
    .addb, .x { cursor: pointer; }
    .x { display: inline-grid; place-items: center; width: 24px; height: 24px; margin-inline-end: -8px; border-radius: 50%; color: var(--ink-mute); }
    .ch-new { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
    .ch-new input { flex: 1 1 140px; min-width: 0; }
    @media (max-width: 639.98px) { .addb { min-height: var(--tap); } .ch-new .btn { min-height: var(--tap); } }
  `,
  host: { class: 'ch', role: 'group', '[attr.aria-label]': 'title' },
  template: `
    <span class="field-label">{{ title }}<app-info [text]="t('call.headers_about', 'Sent with every call to this address, whichever flow calls it. A value is sealed, goes to this address alone and is never shown again.')" /></span>
    <div class="ch-l">
      @for (h of hook().headers; track h) {<span class="chip"><app-i m="access" [s]="12" />{{ h }}<button type="button" class="x" [attr.aria-label]="t('call.header_drop', 'Take the header {name} off', { name: h })" [disabled]="busy()" (click)="keep(h)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
      @if (!adding()) {<button type="button" class="addb" (click)="adding.set(true)"><app-add>{{ t('call.header', 'Header') }}</app-add></button>}
    </div>
    @if (adding()) {
      <div class="ch-new" (keydown.enter)="$event.preventDefault(); add(n.value)" (keydown.escape)="$event.stopPropagation(); close()">
        <input #n autofocus maxlength="100" autocapitalize="off" spellcheck="false" [placeholder]="t('call.header_eg', 'Authorization')" [attr.aria-label]="t('call.header_called', 'Its name')" />
        <input (appSecret)="value = $event" maxlength="4000" [placeholder]="t('call.header_worth', 'Value')" [attr.aria-label]="t('call.header_worth', 'Value')" />
        <button type="button" class="btn sm quiet" (click)="close()">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn sm" [disabled]="busy()" (click)="add(n.value)">{{ t('about.add', 'Add') }}</button>
      </div>
    }
    @if (said()) {<app-late>{{ said() }}</app-late>}
  `,
})
export class CallHeaders {
  readonly hook = input.required<Webhook>();
  readonly changed = output<string[]>();
  private readonly setup = inject(SetupApi);
  protected readonly t = t;
  protected readonly title = t('call.headers', 'Headers');
  protected readonly adding = signal(false);
  protected readonly busy = signal(false);
  protected readonly said = signal('');
  protected value = '';

  private others(name: string) { return this.hook().headers.filter(h => h.toLowerCase() !== name.trim().toLowerCase()).map(h => ({ name: h })); }
  protected close() { this.adding.set(false); this.said.set(''); this.value = ''; }
  protected keep(without: string) { return this.set(this.others(without)); }
  protected async add(name: string) { if (await this.set([...this.others(name), { name: name.trim(), value: this.value }])) this.close(); }
  private async set(headers: { name: string; value?: string }[]) {
    this.busy.set(true);
    this.said.set('');
    try {
      await this.setup.setHeaders(this.hook().id, headers);
      this.changed.emit(headers.map(h => h.name));
      return true;
    } catch (e) {
      this.said.set(refusal(e).lines[0].text);
      return false;
    } finally {
      this.busy.set(false);
    }
  }
}
