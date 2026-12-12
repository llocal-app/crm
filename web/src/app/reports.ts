import { Component, ViewEncapsulation, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from './api';
import { Glyph, Tile, glyphFor } from './crm/marks';
import { ChartKind, ReportsApi, Saved, chosen } from './reports-api';

/** A chart's kind as a small picture: what a report will look like, before it is opened. */
@Component({
  selector: 'crm-mini',
  host: { '[class]': '"mini" + hue()', 'aria-hidden': 'true' },
  template: `
    <svg viewBox="0 0 96 56">
      @switch (kind()) {
        @case ('bars') {<rect x="8" y="9" width="62" height="8" rx="3" /><rect x="8" y="21" width="80" height="8" rx="3" /><rect x="8" y="33" width="46" height="8" rx="3" /><rect x="8" y="45" width="28" height="8" rx="3" class="soft" />}
        @case ('stacked') {<rect x="10" y="26" width="13" height="24" rx="2" /><rect x="10" y="14" width="13" height="10" rx="2" class="soft" /><rect x="31" y="18" width="13" height="32" rx="2" /><rect x="31" y="8" width="13" height="8" rx="2" class="soft" /><rect x="52" y="30" width="13" height="20" rx="2" /><rect x="52" y="20" width="13" height="8" rx="2" class="soft" /><rect x="73" y="12" width="13" height="38" rx="2" /><rect x="73" y="4" width="13" height="6" rx="2" class="soft" />}
        @case ('line') {<path class="area" d="M8 44 L28 36 L46 39 L64 22 L88 12 L88 52 L8 52 Z" /><path class="ln" d="M8 44 L28 36 L46 39 L64 22 L88 12" /><circle cx="88" cy="12" r="3.5" />}
        @case ('ring') {<circle class="track" cx="48" cy="28" r="18" /><circle class="arc" cx="48" cy="28" r="18" stroke-dasharray="72 113" transform="rotate(-90 48 28)" />}
        @case ('funnel') {<rect x="8" y="8" width="80" height="9" rx="3" /><rect x="18" y="21" width="60" height="9" rx="3" /><rect x="28" y="34" width="40" height="9" rx="3" /><rect x="38" y="47" width="20" height="7" rx="3" class="soft" />}
        @case ('number') {<rect x="18" y="16" width="60" height="16" rx="5" /><rect x="30" y="38" width="36" height="6" rx="3" class="soft" />}
        @default {<rect x="8" y="8" width="80" height="6" rx="3" /><rect x="8" y="20" width="80" height="6" rx="3" class="soft" /><rect x="8" y="32" width="80" height="6" rx="3" class="soft" /><rect x="8" y="44" width="52" height="6" rx="3" class="soft" />}
      }
    </svg>
  `,
})
export class Mini {
  readonly kind = input.required<ChartKind>();
  /** The object it is of: one of the six with a hue of its own draws in it. */
  readonly object = input('');
  protected readonly hue = computed(() => (['lead', 'contact', 'account', 'opp', 'case', 'campaign'].includes(glyphFor(this.object())) ? ' o-' + glyphFor(this.object()) : ''));
}

type Load = { state: 'loading' } | { state: 'ready'; reports: Saved[] } | { state: 'failed'; said: string };

/**
 * Reports: the person's own, then each shared folder's, every report a small picture of what
 * it draws, its name and what it is of. The ready-made ones are here from the first day.
 */
@Component({
  selector: 'app-reports',
  imports: [Glyph, Mini, RouterLink, Tile],
  styleUrl: './reports.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="rs-head">
      <h1>Reports</h1>
      <label class="rs-q"><crm-i m="search" [s]="18" /><input type="search" placeholder="Find a report" aria-label="Find a report" #q (input)="typed.set(q.value)" /></label>
      <a class="btn" routerLink="/reports/new"><crm-i m="new" [s]="18" />New report</a>
    </div>
    @switch (load().state) {
      @case ('loading') {
        <div class="rs-grid" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3, 4, 5, 6, 7]; track r) {<div class="card rs-card"><span class="mini bone"></span><span class="skel" [style.width.%]="50 + (r % 3) * 12"></span><span class="skel" [style.width.%]="34"></span></div>}</div>
      }
      @case ('failed') {
        <div class="card state" role="alert"><crm-i m="failed" [s]="24" /><h2>The reports didn’t load</h2><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn" (click)="read()"><crm-i m="refresh" [s]="18" />Try again</button></div></div>
      }
      @case ('ready') {
        @for (g of groups(); track g.name) {
          <section class="rs-folder" [attr.aria-label]="g.name">
            <h2>{{ g.name }}<span class="meta">{{ g.reports.length }}</span></h2>
            <div class="rs-grid">
              @for (r of g.reports; track r.id) {
                <a class="card rs-card" [routerLink]="['/reports', r.id]">
                  <crm-mini [kind]="kindOf(r)" [object]="r.object" />
                  <b>{{ r.name }}</b>
                  <span class="meta"><crm-tile [object]="r.object" size="xs" />{{ about(r) }}</span>
                </a>
              }
            </div>
          </section>
        }
        @if (typed() && !groups().length) {
          <div class="card state"><crm-i m="report" [s]="24" /><p>No report is called “{{ typed() }}”.</p><div class="state-a"><a class="btn primary" routerLink="/reports/new">New report</a></div></div>
        }
      }
    }
  `,
})
export class Reports {
  private readonly api = inject(Api);
  private readonly reports = inject(ReportsApi);
  protected readonly load = signal<Load>({ state: 'loading' });
  protected readonly typed = signal('');
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));

  /** The person's own first, then each folder in turn; a folder nothing matches is left out. */
  protected readonly groups = computed(() => {
    const l = this.load(), q = this.typed().trim().toLowerCase();
    if (l.state !== 'ready') return [];
    const found = l.reports.filter(r => r.name.toLowerCase().includes(q));
    const names = [...new Set(found.filter(r => r.folder).map(r => r.folder))];
    const own = found.filter(r => !r.folder);
    return [...(own.length ? [{ name: 'Yours', reports: own }] : []), ...names.map(name => ({ name, reports: found.filter(r => r.folder === name) }))];
  });

  constructor() {
    if (this.api.browser) this.read();
  }

  protected async read() {
    this.load.set({ state: 'loading' });
    try {
      this.load.set({ state: 'ready', reports: (await this.reports.list()).reports });
    } catch (e) {
      this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' ') });
    }
  }

  /** The chart a report draws: its own choice, or what its shape asks for (a line where its rows are days). */
  protected kindOf(r: Saved): ChartKind {
    const d = r.definition, first = d.rows?.[0] ? this.reports.field(d, d.rows[0].field) : undefined;
    if (!d.chart && first && ['date', 'datetime'].includes(this.api.kind(first.field)) && d.rows![0].by !== 'age') return 'line';
    return chosen(d, undefined, this.api);
  }

  /** What a report is of: its object, and the one beside it. */
  protected about(r: Saved) {
    const d = r.definition, o = this.api.object(d.object)?.plural_label ?? (d.object.charAt(0).toUpperCase() + d.object.slice(1) + 's').replace('ys', 'ies');
    const beside = d.with === 'history' ? 'time in each stage' : this.reports.beside(d)?.label.toLowerCase();
    return beside ? `${o} with ${beside}` : o;
  }
}
