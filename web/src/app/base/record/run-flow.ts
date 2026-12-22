import { Component, inject, input, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { RecordApi } from './api';
import { t } from '../i18n';
import { Toasts } from '../../ui';
import { Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';

/**
 * Run a flow, from a record's menu or a list's selection: the flows switched on that this
 * person may run by hand on these records, each a press, and what that did said in a toast:
 * started, or why not. Opened from the control that asked, as any menu is.
 */
@Component({
  selector: 'app-run-flow',
  imports: [Glyph, Pop, RouterLink],
  template: `
    <app-pop #p role="menu" [label]="t('flow.run_a_flow', 'Run a flow')" align="right">
      <p class="cmenu-head rf-h"><app-i m="by-hand" [s]="18" /><b>{{ ids().length > 1 ? t('flow.run_on_n', 'Run a flow on {n, plural, one {# record} other {# records}}', { n: ids().length }) : t('flow.run_a_flow', 'Run a flow') }}</b></p>
      @if (failed()) {
        <p class="rf-say" role="alert">{{ failed() }}</p>
      } @else if (!flows()) {
        <p class="rf-say meta" role="status">{{ t('common.loading', 'Loading') }}</p>
      } @else if (!flows()!.length) {
        <p class="rf-say meta">{{ t('flow.none_by_hand', 'No flow here is one you may run by hand.') }}</p>
        @if (api.admin()) {<a role="menuitem" routerLink="/setup/flows"><app-i m="flow" [s]="18" />{{ t('flow.go_flows', 'Flows in Setup') }}</a>}
      } @else {
        @for (f of flows(); track f.id) {<button type="button" role="menuitem" [disabled]="busy()" (click)="run(f)"><app-i m="flow" [s]="18" />{{ f.name }}</button>}
      }
    </app-pop>
  `,
  styles: `.rf-h{margin:0}.rf-say{margin:0;padding:6px 10px 10px;max-width:300px}`,
})
export class RunFlow {
  readonly object = input.required<string>();
  readonly ids = input.required<number[]>();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly flows = signal<{ id: number; name: string }[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  private readonly pop = viewChild.required<Pop>('p');

  show(opener: HTMLElement) {
    this.failed.set('');
    this.pop().show(opener);
    this.records.flowsToRun(this.object()).then(f => this.flows.set(f), e => this.failed.set(refusal(e).lines[0].text));
  }

  protected async run(f: { id: number; name: string }) {
    this.busy.set(true);
    try {
      const r = await this.records.runFlow(f.id, this.ids());
      const why = r.skipped[0]?.why;
      this.toasts.show(this.ids().length > 1
        ? t('flow.ran_many', '{flow} started on {n, plural, =0 {no record} one {# record} other {# records}}{left, plural, =0 {} other {; # left out, as it doesn’t fit them}}', { flow: f.name, n: r.started, left: r.skipped.length })
        : r.started ? t('flow.ran_one', '{flow} started on it', { flow: f.name }) : t('flow.ran_none', '{flow} didn’t start: {why, select, unmet {this record doesn’t meet its If} ran {it has run for this record as often as it may} waits {the record waits for an approval} other {this record isn’t yours to change}}', { flow: f.name, why }));
      // Its runs are due now: the pages they change hear of it as they are worked.
      if (r.started) this.api.work();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}
