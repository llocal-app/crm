import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Hit, Obj, Place, Rec, refusal } from '../api';
import { RecordApi } from '../record/api';
import { SalesApi } from '../../sales-api';
import { Shell } from './shell';
import { plural, when } from '../format';
import { Match } from '../marks/match';
import { t } from '../i18n';
import { Count, Face, Glyph, Meaning, Priority, Tile } from '../marks/marks';
import { summary } from '../list/table';
import { ValueOf } from '../list/value';
import { State } from '../marks/state';

interface Found { o: Obj; count: number; records: Rec[]; of?: { field: string; id: number; name: string } }
type Said = NonNullable<Hit['said']> & { on: { id: number; object: string; name: string }[] };

/**
 * Everything a search finds, grouped by object, each group with how many there are and the
 * first few; a rail counts them. The first record of the first group leads as a card. A match
 * is marked once a row, in the name when it is there.
 */
@Component({
  selector: 'app-search',
  styleUrl: './search.css',
  encapsulation: ViewEncapsulation.None,
  imports: [State, Count, Face, Glyph, Match, Priority, RouterLink, Tile, ValueOf],
  template: `
    <form class="s-field only-phone" role="search" (submit)="$event.preventDefault(); ask(sf.value)">
      <app-i m="search" [s]="18" /><input #sf type="search" enterkeyhint="search" autocomplete="off" autocapitalize="off" [value]="q()" [attr.aria-label]="t('search.field', 'Search')" [placeholder]="t('search.field', 'Search')" />
      <button type="button" class="s-clear" [attr.aria-label]="t('search.clear', 'Clear the search')" (click)="sf.value = ''; sf.focus()"><app-i m="close" [s]="16" [b]="true" /></button>
    </form>
    @if (failed()) {
      <app-state m="failed" tone="bad" [line]="failed()!"><button type="button" class="btn" (click)="run()"><app-i m="refresh" [s]="18" />Try again</button></app-state>
    } @else if (!found()) {
      <div class="search" role="status" aria-label="Searching">
        <div class="s-rail">@for (r of [0, 1, 2]; track r) {<span class="skel" [style.width.px]="90"></span>}</div>
        <div class="s-main"><div class="sheet skel-t">@for (r of [0, 1, 2, 3, 4]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="26 + r * 4"></span><span class="skel" [style.width.%]="14"></span></div>}</div></div>
      </div>
    } @else if (!total()) {
      @if (places().length) {
        <!-- Nothing holds the words, but a place answers to them: it is offered, with what it does here. -->
        <p class="s-q" role="status">{{ t('search.no_records', 'No record holds “{q}”. It is a place:', { q: q() }) }}</p>
        <div class="sheet s-go">@for (p of places(); track p.kind + p.name) {<button type="button" class="s-place" (click)="shell.go(p)"><span class="t">{{ p.label }}</span>@if (p.says) {<span class="m">{{ p.says }}</span>}<app-i m="go" [s]="14" [b]="true" /></button>}</div>
      } @else {
        <app-state m="search" [line]="q().trim().includes(' ') ? t('search.none_words', 'Nothing found for “{q}”. Try fewer words.', { q: q() }) : t('search.none', 'Nothing found for “{q}”.', { q: q() })" />
      }
    } @else {
      <p class="s-q" role="status">{{ plural(total(), 'result') }} for “{{ q() }}”</p>
      <div class="search">
        <nav class="s-rail" aria-label="Results by object" [class.alone]="!found()!.length">
          <a href="" [class.on]="!only()" (click)="$event.preventDefault(); only.set('')"><span class="l">All</span><app-count [n]="total()" /></a>
          @for (g of found(); track g.o.name) {
            <a href="" [class.on]="only() === g.o.name" (click)="$event.preventDefault(); only.set(g.o.name)"><app-tile [object]="g.o.name" size="sm" /><span class="l">{{ g.o.plural_label }}</span><app-count [n]="g.count" /></a>
          }
        </nav>
        <div class="s-main">
          @if (top(); as hit) {
            <a class="card tophit" [routerLink]="['/o', hit.o.name, hit.rec['id']]">
              <app-tile [object]="hit.o.name" size="lg" />
              <div class="th-t"><h1><app-match [text]="hit.name" [q]="q()" /></h1><p class="meta"><span class="pt">{{ hit.o.label }}</span>@for (p of hit.line; track $index) {{{ ' ' }}<span class="pt">{{ p }}</span>}@if (hit.rec['owner_id.name'] && !api.cat()?.alone) {{{ ' ' }}<span class="pt who"><app-face [name]="hit.rec['owner_id.name']" size="sm" />{{ hit.rec['owner_id.name'] }}</span>}</p>
                @if (sums(); as m) {<p class="th-s">@if (m.open != null) {<span><app-tile object="opportunity" size="xs" />{{ api.money(m.open) }} open</span>}@if (m.cases) {<span><app-tile object="case" size="xs" />{{ plural(m.cases, 'open case') }}</span>}</p>}
              </div>
              <app-i m="go" class="th-go" />
            </a>
          }
          @for (g of groups(); track g.o.name) {
            @let sum = sumOf(g.o);
            <section [attr.aria-labelledby]="'s-' + g.o.name">
              <div class="s-h"><app-tile [object]="g.o.name" size="sm" /><h2 [id]="'s-' + g.o.name">{{ g.o.plural_label }}</h2>@if (g.count) {<a class="s-all" [routerLink]="['/o', g.o.name]" [queryParams]="allOf(g)">All {{ g.count }}<app-i m="go" [s]="14" [b]="true" /></a>}</div>
              <div class="sheet">
                @for (r of g.records; track r['id']) {
                  @let name = title(g.o, r);
                  <a class="hit" [routerLink]="['/o', g.o.name, r['id']]">
                    @if (person(g.o)) {<app-face [name]="name" />}
                    <span class="h-t"><b><app-match [text]="name" [q]="q()" /></b><span class="m">@if (r['priority']) {<app-priority [level]="r['priority']" />}@for (p of line(g.o, r); track $index) {{{ ' ' }}<span class="pt">{{ p }}</span>}</span></span>
                    @if (sum.stage; as f) {<span class="h-e"><app-value [object]="g.o.name" [field]="f" [rec]="r" /></span>}
                    @if (sum.amount; as f) {<span class="h-n">@if (r[f.name] > 0) {<i class="amb" [class.stale]="api.stalled(r) && !api.closed(g.o.name, r)" [class.rest]="api.closed(g.o.name, r)" [style.inline-size.px]="4 + (r[f.name] / most(g, f.name)) * 56" aria-hidden="true"></i>}@if (r[f.name] != null) {{{ api.money(r[f.name]) }}}</span>}
                    @if (sum.date; as f) {<span class="h-d"><app-value [object]="g.o.name" [field]="f" [rec]="r" /></span>}
                  </a>
                }
              </div>
            </section>
          }
          @if (!only() && said().length) {
            <section aria-labelledby="s-said">
              <div class="s-h"><app-i m="chat" [s]="18" /><h2 id="s-said">In what was said</h2></div>
              <div class="sheet">
                @for (s of said(); track s.item) {
                  <div class="said">
                    <span class="sd-k" aria-hidden="true"><app-i [m]="kindOf(s.kind)" [s]="16" /></span>
                    <span class="sd-t"><span class="sd-w"><app-match [text]="s.excerpt" [q]="q()" /></span>
                      <span class="m">@if (s.by) {<span class="pt">{{ s.by }}</span>}<span class="pt">{{ when(s.at) }}</span></span></span>
                    <span class="sd-on">@for (r of s.on; track r.id) {<a class="chip" [routerLink]="['/o', r.object, r.id]"><app-tile [object]="r.object" size="xs" />{{ r.name }}</a>}</span>
                  </div>
                }
              </div>
            </section>
          }
        </div>
      </div>
    }
  `,
})
export class Search {
  readonly q = input('');
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly sales = inject(SalesApi);
  private readonly router = inject(Router);
  protected readonly t = t;
  protected readonly plural = plural;
  protected readonly found = signal<Found[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly only = signal('');
  /** Records found by what was said on them: a message the person may read, with its words. */
  protected readonly said = signal<Said[]>([]);
  /** The places that answer to what was typed, offered when no record holds it. */
  protected readonly places = signal<Place[]>([]);
  protected readonly shell = inject(Shell);
  protected readonly total = computed(() => (this.found() ?? []).reduce((n, g) => n + g.count, 0) + this.said().length);
  protected readonly when = when;
  protected kindOf(kind: string): Meaning { return ({ email: 'mail', call: 'call', meeting: 'meeting', chat: 'chat', note: 'note' } as Record<string, Meaning>)[kind] ?? 'note'; }
  protected readonly shown = computed(() => (this.found() ?? []).filter(g => !this.only() || g.o.name === this.only()));
  /** The groups under the top hit, which is not said again in its own. */
  protected readonly groups = computed(() => {
    const top = this.top();
    return this.shown().map(g => (top && g.o === top.o ? { ...g, records: g.records.slice(1) } : g)).filter(g => g.records.length);
  });
  /** The best match leads: the first record of the first group, when everything is shown. */
  protected readonly top = computed(() => {
    const g = this.only() ? undefined : this.found()?.[0];
    if (!g) return undefined;
    const rec = g.records[0];
    return { o: g.o, rec, name: this.title(g.o, rec), line: this.line(g.o, rec) };
  });
  /** An account leading as the top hit carries its sums: what is open of its deals, and its open cases. */
  protected readonly sums = signal<{ open?: number; cases: number } | undefined>(undefined);
  private runs = 0;

  constructor() {
    effect(() => {
      this.q();
      if (this.api.cat()) untracked(() => this.run());
    });
  }

  protected sumOf(o: Obj) { return summary(this.api, o); }
  /** Open before closed, then the most pressing first, as the company's priorities rise; otherwise as they came. */
  private openFirst(o: Obj, records: Rec[]) {
    const ranks = this.api.field(o.name, 'priority')?.values?.map(v => v.value) ?? [], rank = (r: Rec) => ranks.indexOf(r['priority']);
    return [...records].sort((a, b) => +this.api.closed(o.name, a) - +this.api.closed(o.name, b) || rank(b) - rank(a));
  }
  /** A record that is a person leads its row with a face. */
  protected person(o: Obj) { return o.name === 'contact' || o.name === 'lead'; }
  /** The largest amount among a group's rows: the length every other is drawn against. */
  protected most(g: Found, field: string) { return Math.max(1, ...g.records.map(r => +(r[field] ?? 0))); }
  /** On a phone the words are changed where the results are: the field is on the page. */
  protected ask(q: string) { if (q.trim()) this.router.navigate(['/search'], { queryParams: { q: q.trim() } }); }
  protected allOf(g: Found) { return g.of ? { scope: 'all', f: JSON.stringify([{ field: g.of.field, op: '=', value: g.of.id, name: g.of.name }]) } : { q: this.q(), scope: 'all', f: '[]' }; }
  /** A record named by a number (a case) is called by its subject; its number is said in its line. */
  private numbered(o: Obj) { const f = this.sumOf(o).name; return f?.type === 'auto_number' && o.fields.some(x => x.name === 'subject') ? f : undefined; }
  protected title(o: Obj, r: Rec) { return '' + ((this.numbered(o) ? r['subject'] : undefined) ?? r[this.sumOf(o).name?.name ?? 'id'] ?? ''); }
  /** A result's quiet line: its number if it is named by one, where it belongs, then the first things its own list shows. */
  protected line(o: Obj, r: Rec) {
    const s = this.sumOf(o), n = this.numbered(o);
    return [n && r[n.name] != null ? '#' + Number(r[n.name]) : undefined, s.sub && r[s.sub.name + '.name'], ...s.rest.filter(f => f.name !== 'priority' && (!n || f.name !== 'subject') && !(s.date && ['date', 'datetime'].includes(this.api.kind(f)))).slice(0, 2).map(f => (f.type === 'lookup' ? r[f.name + '.name'] : ['date', 'datetime'].includes(this.api.kind(f)) && r[f.name] ? when(r[f.name]) : (f.values?.find(v => v.value === r[f.name])?.label ?? r[f.name])))].filter(v => v != null && v !== '' && typeof v !== 'object' && typeof v !== 'boolean').map(String);
  }

  /** Every object the person may read is asked how many of its records the words are found in; those with any give their first few. */
  protected async run() {
    const mine = ++this.runs, q = this.q().trim();
    this.found.set(undefined);
    this.said.set([]);
    this.places.set([]);
    this.sums.set(undefined);
    this.failed.set('');
    this.only.set('');
    if (!q) return this.found.set([]);
    const objects = (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.views?.length);
    try {
      const counts = await Promise.all(objects.map(o => this.api.totals(o.name, { q })));
      const hit = objects.map((o, i) => ({ o, count: counts[i].count })).filter(g => g.count);
      // Where work is ranked by how pressing it is (a case's priority), the open come first, as everywhere on the desk.
      const pressing = (o: Obj) => (this.sumOf(o).stage && this.api.field(o.name, 'priority') ? [this.sumOf(o).stage!.name] : undefined);
      const [pages, said] = await Promise.all([Promise.all(hit.map(g => this.api.list(g.o.name, { q, fields: [...this.sumOf(g.o).asked, ...(this.numbered(g.o) ? ['subject'] : [])], sort: pressing(g.o), limit: 6 }))), this.api.search(q)]);
      if (mine !== this.runs) return;
      // One row for each thing said, with every record it sits on.
      const items = new Map<number, Said>();
      for (const h of said.records) if (h.said) (items.get(h.said.item) ?? items.set(h.said.item, { ...h.said, on: [] }).get(h.said.item)!).on.push({ id: h.id, object: h.object, name: h.title || h.name });
      this.said.set([...items.values()]);
      this.places.set(said.go ?? []);
      // On the desk its cases come first; then the group whose first record's name starts with what was typed.
      const starts = (g: Found) => (this.shell.app() === 'service' && g.o.name === 'case' ? 0 : String(g.records[0]?.[this.sumOf(g.o).name?.name ?? ''] ?? '').toLowerCase().startsWith(q.toLowerCase()) ? 1 : 2);
      const found = hit.map((g, i) => ({ ...g, records: pressing(g.o) ? this.openFirst(g.o, pages[i].records) : pages[i].records })).filter(g => g.records.length).sort((a, b) => starts(a) - starts(b));
      this.found.set(found);
      // What belongs to the best match is found with it: an account's opportunities and cases.
      const top = found[0];
      if (!top) return;
      const [related, account] = await Promise.all([this.records.related(top.o.name, top.records[0]['id']), top.o.name === 'account' ? this.sales.account(top.records[0]['id']) : undefined]);
      if (mine !== this.runs) return;
      if (account) this.sums.set({ open: account.hidden.includes('amount') || !account.opportunities?.count ? undefined : (account.opportunities.sums?.['amount'] ?? undefined), cases: account.cases?.count ?? 0 });
      const id = top.records[0]['id'] as number;
      const more = await Promise.all(related.filter(l => l.count && this.api.object(l.object)?.kind === 'record' && !found.some(g => g.o.name === l.object)).map(async l => {
        const o = this.api.object(l.object)!, stage = this.sumOf(o).stage;
        // What is still open comes before what is closed, the most pressing first: a group's few never hide an open one behind All.
        const records = stage && this.api.field(o.name, 'priority') && l.count > l.records.length ? (await this.api.list(o.name, { scope: 'all', filters: [{ field: l.field, op: '=', value: id }], sort: [stage.name], fields: [...this.sumOf(o).asked, ...(this.numbered(o) ? ['subject'] : [])], limit: l.records.length })).records : l.records;
        return { o, count: l.count, records: this.api.field(o.name, 'priority') ? this.openFirst(o, records) : records, of: { field: l.field, id, name: String(top.records[0][this.sumOf(top.o).name?.name ?? 'id']) } };
      }));
      if (mine !== this.runs) return;
      this.found.set([...found, ...more]);
    } catch (e) {
      if (mine === this.runs) this.failed.set(refusal(e).lines[0].text);
    }
  }
}
