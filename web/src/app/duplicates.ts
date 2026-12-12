import { Component, ViewEncapsulation, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { again } from './crm/again';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './api';
import { called } from './crm/format';
import { KeyRow, Keys, typing } from './crm/keys';
import { Count, Glyph, Key, Tile } from './crm/marks';
import { mergedToast } from './crm/same-merge';
import { SamePair, chosen, planned } from './crm/same-pair';
import { State } from './crm/state';
import { PairDetail, PairOf, Same } from './same-api';
import { t } from './i18n';
import { Toasts } from './ui';

interface Waiting { pair: PairOf; object: string; recs: Rec[]; group: number }

const keys: KeyRow[] = [['M', 'Merge'], ['N', 'Not the same'], ['J', 'Next pair'], ['K', 'Previous pair']];

/**
 * Duplicates: the pairs the rules found, cleared like an inbox. A pair is the two records as a
 * merge would leave them (what they were matched on, what differs and whose value wins, what
 * hangs on each), and two answers, each one press: Merge and Not the same; then the next.
 * The waiting pairs stand down the left on a computer; a phone takes them one at a time with
 * the answers under the thumb.
 */
@Component({
  selector: 'app-duplicates',
  styleUrl: './duplicates.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Glyph, Key, Keys, RouterLink, SamePair, State, Tile],
  host: { '(document:keydown)': 'keyed($event)' },
  template: `
    <header class="dq-head">
      <h1>Duplicates</h1>
      @if (decisions(all()); as n) {<crm-count [n]="n" tone="soon" />}
      <span class="grow"></span>
      @if (objects().length > 1) {
        <div class="dq-chips" role="group" aria-label="Which records">
          <button type="button" class="chip" [class.on]="!only()" [attr.aria-pressed]="!only()" (click)="only.set('')">All</button>
          @for (o of objects(); track o.name) {
            <button type="button" class="chip" [class.on]="only() === o.name" [attr.aria-pressed]="only() === o.name" (click)="only.set(o.name)"><crm-tile [object]="o.name" size="xs" />{{ o.label }}<span class="meta">{{ o.n }}</span></button>
          }
        </div>
      }
      @if (all()?.length) {<crm-keys [keys]="keys" />}
      @if (api.admin()) {<a class="btn sm" routerLink="/setup/duplicates"><crm-i m="setup" [s]="16" />{{ t('same.rules_link', 'Duplicate rules') }}</a>}
    </header>
    @if (!api.admin()) {<p class="meta dq-rules"><crm-i m="rules" [s]="14" />{{ t('same.rules_admins', 'Each pair says the rule that found it. Rules are an Admin’s to change, in Setup: ask yours to block a duplicate, or to warn about one.') }}</p>}
    @if (failed(); as said) {
      <crm-state m="failed" tone="bad" [line]="said"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></crm-state>
    } @else if (!all()) {
      <div class="dq" role="status" aria-label="Loading">
        <div class="dq-list sheet hide-phone">@for (r of [0, 1, 2, 3]; track r) {<div class="dq-row bone"><span class="skel sq"></span><span class="skel" [style.width.%]="50 + r * 8"></span></div>}</div>
        <div class="dq-main"><div class="dq-bone sheet">@for (r of [0, 1, 2, 3, 4, 5]; track r) {<div><span class="skel" [style.width.%]="30"></span><span class="skel" [style.width.%]="60"></span><span class="skel" [style.width.%]="55"></span></div>}</div></div>
      </div>
    } @else if (!shown().length) {
      <crm-state m="done" [line]="only() ? 'None of these wait' : 'Nothing waits. The rules will put any new pair here.'">@if (api.admin()) {<a class="btn" routerLink="/setup/duplicates"><crm-i m="setup" [s]="18" />Duplicate rules</a>}</crm-state>
    } @else {
      <div class="dq">
        <ul class="dq-list sheet hide-phone" aria-label="Waiting">
          @for (d of rows(); track d[0].group) {
            @let on = d.includes(current()!);
            <li>
              <button type="button" class="dq-row" [class.on]="on" [attr.aria-current]="on ? 'true' : null" (click)="at.set(d[0].pair.id)">
                <crm-tile [object]="d[0].object" size="sm" />
                <span class="dq-t"><b>{{ names(d) }}</b><span class="meta">@if (d.length > 1) {{{ t('same.group_of', '{n, plural, one {# record} other {# records}}', { n: records(d) }) }} · }{{ d[0].pair.rule }}</span></span>
              </button>
            </li>
          }
        </ul>
        <div class="dq-main">
          <p class="dq-of only-phone" aria-live="polite">{{ decisions(shown().slice(0, place() + 1)) }} of {{ decisions(shown()) }}<span class="grow"></span>
            <button type="button" class="btn quiet icon" aria-label="Previous pair" [disabled]="!place()" (click)="step(-1)"><crm-i m="back" [s]="18" /></button>
            <button type="button" class="btn quiet icon" aria-label="Next pair" [disabled]="place() >= shown().length - 1" (click)="step(1)"><crm-i m="go" [s]="18" /></button>
          </p>
          @if (detail(); as d) {
            <div class="dq-why">
              <crm-i m="ask" [s]="18" />
              <span><b [title]="d.sureness + '% sure'">{{ d.rule }}</b>@for (v of matchedValues(d); track $index) {<span class="dq-hit">{{ v }}</span>}</span>
            </div>
            <crm-same-pair [object]="current()!.object" [recs]="d.records" [plan]="d.plan" [matched]="d.fields" [(keep)]="keep" [(picks)]="picks" />
            <div class="dq-acts">
              @if (wrong()) {<p class="form-error" role="alert"><crm-i m="late" [s]="18" />{{ wrong() }}</p>}
              <span class="grow hide-phone"></span>
              @if (asking()) {
                <button type="button" class="btn" (click)="asking.set(false)">{{ t('same.back', 'Back') }}</button>
                <button type="button" class="btn primary" [disabled]="busy()" (click)="merge()"><crm-i m="merge" [s]="18" />{{ t('same.confirm', 'Keep {kept}, merge {gone} into it', { kept: called(stays(d)?.['name']), gone: called(goes(d)?.['name']) }) }}<crm-key>M</crm-key></button>
              } @else {
                <button type="button" class="btn" [disabled]="busy()" (click)="apart()"><crm-i m="apart" [s]="18" />Not the same<crm-key>N</crm-key></button>
                <button type="button" class="btn primary" [disabled]="busy()" (click)="asking.set(true)"><crm-i m="merge" [s]="18" />Merge<crm-key>M</crm-key></button>
              }
            </div>
          } @else if (detailFailed(); as said) {
            <crm-state m="failed" tone="bad" [line]="said"><button type="button" class="btn" (click)="open(at()!)"><crm-i m="refresh" [s]="18" />Try again</button></crm-state>
          } @else {
            <div class="dq-bone sheet" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3, 4, 5]; track r) {<div><span class="skel" [style.width.%]="30"></span><span class="skel" [style.width.%]="60"></span><span class="skel" [style.width.%]="55"></span></div>}</div>
          }
        </div>
      </div>
    }
  `,
})
export class Duplicates {
  protected readonly api = inject(Api);
  private readonly same = inject(Same);
  private readonly toasts = inject(Toasts);
  protected readonly keys = keys;
  private readonly keysPop = viewChild(Keys);

  protected readonly all = signal<Waiting[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly only = signal('');
  protected readonly at = signal<number | undefined>(undefined);
  private readonly details = signal(new Map<number, PairDetail>());
  protected readonly detailFailed = signal('');
  protected readonly keep = signal(0);
  protected readonly picks = signal<Record<string, number>>({});
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  /** Merge pressed once: the last press says which record stays and which goes into it. */
  protected readonly asking = signal(false);
  protected readonly called = called;
  protected stays(d: PairDetail) { return d.records.find(r => r['id'] === this.keep()); }
  protected goes(d: PairDetail) { return d.records.find(r => r['id'] !== this.keep()); }

  protected readonly shown = computed(() => (this.all() ?? []).filter(w => !this.only() || w.object === this.only()));
  protected readonly objects = computed(() => {
    const n = new Map<string, Waiting[]>();
    for (const w of this.all() ?? []) n.set(w.object, [...(n.get(w.object) ?? []), w]);
    return [...n].map(([name, ws]) => ({ name, label: this.api.object(name)?.plural_label ?? name, n: this.decisions(ws) }));
  });
  protected readonly place = computed(() => Math.max(0, this.shown().findIndex(w => w.pair.id === this.at())));
  protected readonly current = computed(() => this.shown()[this.place()]);
  protected readonly detail = computed(() => (this.at() ? this.details().get(this.at()!) : undefined));

  constructor() {
    if (!this.api.browser) return;
    this.load();
    const live = again(() => this.load());
    const stop = this.api.onChange(object => (object === 'same' || object === '*') && !this.busy() && live());
    effect(onCleanup => onCleanup(() => stop()));
    // The pair in hand is always one shown; opening it reads it, and the next is read ahead.
    effect(() => {
      const shown = this.shown(), at = this.at();
      untracked(() => {
        if (!shown.length) return;
        const here = shown.find(w => w.pair.id === at) ?? shown[0];
        if (here.pair.id !== at) return this.at.set(here.pair.id);
        this.open(here.pair.id);
        const next = shown[shown.indexOf(here) + 1];
        if (next) this.read(next.pair.id);
      });
    });
  }

  protected async load() {
    try {
      const groups = await this.same.queue();
      this.all.set(groups.flatMap((g, i) => g.pairs.map(pair => ({ pair, object: g.records[0]['_object'] as string, recs: pair.records.map(id => g.records.find(r => r['id'] === id)!), group: i }))));
      this.failed.set('');
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  private async read(id: number) {
    if (this.details().has(id)) return this.details().get(id)!;
    const d = await this.same.pair(id);
    this.details.update(m => new Map(m).set(id, d));
    return d;
  }

  protected async open(id: number) {
    this.detailFailed.set('');
    this.wrong.set('');
    this.asking.set(false);
    try {
      const d = await this.read(id);
      if (this.at() !== id) return;
      this.keep.set(d.plan.keep_id);
      this.picks.set(planned(d.plan));
    } catch (e) {
      if (this.at() === id) this.detailFailed.set(refusal(e).lines[0].text);
    }
  }

  protected readonly t = t;
  /** The list: one row a decision, a group of three or more records being one. */
  protected readonly rows = computed(() => {
    const by = new Map<number, Waiting[]>();
    for (const w of this.shown()) by.set(w.group, [...(by.get(w.group) ?? []), w]);
    return [...by.values()];
  });
  private ids(d: Waiting[]) { return [...new Map(d.flatMap(w => w.recs).map(r => [r['id'], r])).values()]; }
  protected names(d: Waiting[]) { return this.ids(d).map(r => called(r['name'])).join(' · '); }
  protected records(d: Waiting[]) { return this.ids(d).length; }
  /** How many decisions wait: the pairs of a group are one. */
  protected decisions(ws: Waiting[] | undefined) { return new Set((ws ?? []).map(w => w.group)).size; }
  protected matchedValues(d: PairDetail) {
    const r = d.records[0];
    return [...new Set(d.fields.map(f => String(r[f + '.name'] ?? r[f] ?? '')).filter(Boolean))];
  }

  protected step(by: number) {
    const to = this.shown()[this.place() + by];
    if (to) this.at.set(to.pair.id);
  }

  /** The pair answered goes, and the next one comes up in its place. */
  private done(id: number) {
    const i = this.place(), left = this.shown().filter(w => w.pair.id !== id);
    this.all.update(all => all!.filter(w => w.pair.id !== id));
    this.at.set(left[Math.min(i, left.length - 1)]?.pair.id);
  }

  protected async merge() {
    const d = this.detail(), w = this.current();
    if (!d || !w || this.busy()) return;
    const keep = this.keep(), lose = d.records.find(r => r['id'] !== keep)!['id'];
    this.busy.set(true);
    try {
      const made = await this.same.merge(w.object, keep, lose, chosen(d.plan, d.records, this.picks()));
      mergedToast(this.toasts, this.same, made.merge_id, SamePair.nameAfter(d.records, keep, this.picks()));
      this.done(d.id);
      this.details.set(new Map());
      await this.load();
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async apart() {
    const d = this.detail();
    if (!d || this.busy()) return;
    this.busy.set(true);
    try {
      await this.same.apart(d.id);
      this.toasts.show('Not the same: they won’t be paired again');
      this.done(d.id);
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected keyed(e: KeyboardEvent) {
    if (typing(e) || e.metaKey || e.ctrlKey || e.altKey || !this.shown().length) return;
    const act = ({ m: () => (this.asking() ? this.merge() : this.asking.set(true)), n: () => this.apart(), j: () => this.step(1), k: () => this.step(-1), '?': () => this.keysPop()?.toggle() } as Record<string, () => unknown>)[e.key];
    if (!act) return;
    e.preventDefault();
    act();
  }
}
