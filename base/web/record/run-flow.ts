import { Component, inject, input, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { FlowToRun, RecordApi } from './api';
import { t } from '../i18n';
import { Toasts } from '../../ui';
import { Dialog } from '../form/form';
import { Glyph, Late } from '../marks/marks';
import { Pop } from '../marks/pop';

@Component({
  selector: 'app-run-flow',
  imports: [Dialog, Glyph, Late, Pop, RouterLink],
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
        @for (f of flows(); track f.id) {<button type="button" role="menuitem" [disabled]="busy()" (click)="f.inputs?.length ? ask(f) : run(f)"><app-i m="flow" [s]="18" />{{ f.name }}</button>}
      }
    </app-pop>
    @if (asking(); as f) {
      <app-dialog [open]="true" (closed)="asking.set(undefined)">
        <h2 head>{{ f.name }}</h2>
        <form (submit)="$event.preventDefault(); run(f)">
          <div class="dialog-body rf-ask">
          @for (q of f.inputs; track q.name) {
            @if (q.kind === 'yes') {<label class="rf-yes"><input type="checkbox" [checked]="!!given()[q.name]" (change)="give(q.name, $any($event.target).checked)" />{{ q.label }}</label>}
            @else {
              <div class="field"><label [for]="'rf-' + q.name">{{ q.label }}</label>
                @if (q.kind === 'choice') {<select [id]="'rf-' + q.name" (change)="give(q.name, $any($event.target).value)"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (c of q.choices; track c) {<option [value]="c" [selected]="given()[q.name] === c">{{ c }}</option>}</select>}
                @else {<input [id]="'rf-' + q.name" [type]="q.kind === 'number' ? 'number' : q.kind === 'date' ? 'date' : 'text'" step="any" [class.invalid]="!!wrong()[q.name]" (input)="give(q.name, q.kind === 'number' && $any($event.target).value ? +$any($event.target).value : $any($event.target).value)" />}
                @if (wrong()[q.name]; as e) {<app-late>{{ e }}</app-late>}
              </div>
            }
          }
          </div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="asking.set(undefined)">{{ t('common.cancel', 'Cancel') }}</button><button type="submit" class="btn primary" [disabled]="busy()">{{ t('flow.run_it', 'Run it') }}</button></footer>
        </form>
      </app-dialog>
    }
  `,
  styles: `.rf-h{margin:0}.rf-say{margin:0;padding:6px 10px 10px;max-width:300px}.rf-ask{display:grid;gap:var(--space-4)}.rf-yes{display:flex;align-items:center;gap:8px;min-height:36px}`,
})
export class RunFlow {
  readonly object = input.required<string>();
  readonly ids = input.required<number[]>();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly flows = signal<FlowToRun[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  private readonly pop = viewChild.required<Pop>('p');

  show(opener: HTMLElement) {
    this.failed.set('');
    this.pop().show(opener);
    this.records.flowsToRun(this.object()).then(f => this.flows.set(f), e => this.failed.set(refusal(e).lines[0].text));
  }

  protected readonly asking = signal<FlowToRun | undefined>(undefined);
  protected readonly given = signal<Record<string, unknown>>({});
  protected readonly wrong = signal<Record<string, string>>({});
  protected give(name: string, value: unknown) {
    this.given.update(g => ({ ...g, [name]: value }));
    this.wrong.update(w => ({ ...w, [name]: '' }));
  }
  protected ask(f: FlowToRun) {
    this.given.set({});
    this.wrong.set({});
    this.asking.set(f);
  }

  protected async run(f: FlowToRun) {
    this.busy.set(true);
    try {
      const r = await this.records.runFlow(f.id, this.ids(), f.inputs?.length ? this.given() : undefined);
      this.asking.set(undefined);
      const why = r.skipped[0]?.why;
      this.toasts.show(this.ids().length > 1
        ? t('flow.ran_many', '{flow} started on {n, plural, =0 {no record} one {# record} other {# records}}{left, plural, =0 {} other {; # left out, as it doesn’t fit them}}', { flow: f.name, n: r.started, left: r.skipped.length })
        : r.started ? t('flow.ran_one', '{flow} started on it', { flow: f.name }) : t('flow.ran_none', '{flow} didn’t start: {why, select, unmet {this record doesn’t meet its If} ran {it has run for this record as often as it may} waits {the record waits for an approval} other {this record isn’t yours to change}}', { flow: f.name, why }));
      if (r.started) this.api.work();
    } catch (e) {
      const lines = refusal(e).lines;
      this.wrong.set(Object.fromEntries(lines.filter(l => l.field.startsWith('inputs.')).map(l => [l.field.slice(7), l.text])));
      if (!Object.keys(this.wrong()).length) this.toasts.show(lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}
