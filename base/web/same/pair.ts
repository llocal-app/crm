import { Component, ViewEncapsulation, computed, effect, inject, input, model, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field, Rec } from '../api';
import { t } from '../i18n';
import { Hanging, MergePlan } from './api';
import { called, when } from '../format';
import { Count, Face, Glyph, glyphFor } from '../marks/marks';
import { ValueOf } from '../list/value';

/** Fields that say who or where a record is: shown, quiet, when the two agree on them. */
const known = ['email', 'phone', 'mobile', 'account_id', 'company', 'title', 'website', 'billing_city', 'city', 'industry', 'type', 'status'];

let pairs = 0;

/**
 * Two records that may be one, as a merge would leave them. At the top the two records, a
 * choice of which stays (each numbered, with what hangs on it); then the record as it will be,
 * each value marked with the number of the record it comes from (a press takes the other's),
 * and under it, struck, the other's value the merge lets go;
 * then, behind Compare all fields, the two side by side, a row a field: what they matched on
 * washed amber, the value that wins ringed and the other struck (a press takes it instead), the
 * fields they agree on folded behind one more press. A phone keeps the two records in view at the top as it scrolls.
 *
 *   <crm-same-pair object="contact" [recs]="[a, b]" [plan]="plan" [matched]="['email']" [(keep)]="keep" [(picks)]="picks" />
 */
@Component({
  selector: 'crm-same-pair',
  styleUrl: './same.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Face, Glyph, RouterLink, ValueOf],
  template: `
    @let o = api.object(object())!;
    <div class="sp" role="group" [attr.aria-label]="label()">
      <span class="sp-l sp-corner" aria-hidden="true"></span>
      <div class="sp-hs" role="radiogroup" [attr.aria-label]="t('same.which_stays', 'Which one stays')">
        @for (r of recs(); track r['id']; let s = $index) {
          <div class="sp-h" [class.stays]="r['id'] === keep()">
            <label class="sp-pick" [title]="t('same.keep_instead', 'Keep this one instead')">
              <input type="radio" [name]="name" [checked]="r['id'] === keep()" (change)="stay(r['id'])" [attr.aria-label]="t('same.keep_named', 'Keep {name}', { name: called(r['name']) })" />
              <span class="sp-mark" [class.b]="s">{{ s + 1 }}</span>
              @if (r['id'] === keep()) {<span class="sp-stay">{{ t('same.this_stays', 'This one stays') }}</span>} @else {<span class="sp-keep">{{ t('same.keep_instead', 'Keep this one instead') }}</span>}
            </label>
            <span class="sp-who">
              <a class="sp-name" [routerLink]="['/o', object(), r['id']]">{{ called(r[o.name_field ?? 'name'] ?? r['name']) }}</a>
              <span class="meta">@if (!api.cat()?.alone && r['owner_id.name']) {<crm-face [name]="r['owner_id.name']" size="sm" class="hide-phone" />{{ r['owner_id.name'] }} · }{{ added(r) }}</span>
            </span>
            <!-- On a phone the chips are marks and counts: a press on one names them all. -->
            <span class="sp-f" [class.moves]="r['id'] !== keep()" [class.named]="named()">
              @for (h of hangs(r['id']); track h.object + h.label) {
                <button type="button" class="sp-hg" [title]="r['id'] !== keep() ? 'Moves to the one that stays' : h.label" [attr.aria-label]="t('same.hangs', '{what}: {n, number}', { what: h.label, n: h.count })" (click)="named.set(!named())">@if (r['id'] !== keep()) {<crm-i m="then" [s]="12" [b]="true" />}<crm-i [m]="glyph(h)" [s]="14" /><span class="sp-hl">{{ h.label }}</span><crm-count [n]="h.count" /></button>
              } @empty {
                <span class="meta">{{ t('same.nothing_related', 'No related records') }}</span>
              }
            </span>
          </div>
        }
      </div>

      <section class="sp-after" [attr.aria-label]="t('same.after', 'As it will be')">
        <h3><crm-i m="merge" [s]="16" />{{ t('same.after', 'As it will be') }}</h3>
        <p class="sp-says">{{ t('same.goes_into', 'Record {m} goes into record {n}, with all that hangs on it.', { n: stayN(), m: 3 - stayN() }) }}</p>
        <dl>
          @for (row of open(); track row.f.name) {
            @let from = source(row);
            <div [class.sp-hit]="row.hit" [class.sp-wide]="row.f.type === 'email' || row.f.type === 'url' || row.f.type === 'long_text'">
              <dt>{{ row.f.label }}</dt>
              <dd>
                @if (row.differs) {
                  <button type="button" class="sp-a" [title]="t('same.take_other', 'Take the other one')" [attr.aria-label]="t('same.after_value', '{field}: {value}, from {n}. Take the other one', { field: row.f.label, value: said(recs()[from], row.f), n: from + 1 })" (click)="pick(row.f.name, recs()[1 - from]['id'])">
                    <span class="sp-mark" [class.b]="from">{{ from + 1 }}</span><span class="sp-x">@if (empty(recs()[from], row.f)) {<span class="meta">Empty</span>} @else {<crm-value [object]="object()" [field]="row.f" [rec]="recs()[from]" [plain]="true" [long]="true" />}</span><crm-i m="in-turn" [s]="14" class="sp-flip" />
                  </button>
                  @if (both(row.f.name) && !empty(recs()[1 - from], row.f)) {
                    <span class="sp-too"><span class="chip">{{ t('same.kept_too', '{kind, select, email {Kept as another address} other {Kept as another number}}', { kind: row.f.type === 'email' ? 'email' : 'phone' }) }}</span><span class="sp-mark" [class.b]="1 - from">{{ 2 - from }}</span><span class="sp-x">{{ said(recs()[1 - from], row.f) }}</span></span>
                  } @else {
                    <button type="button" class="sp-lost" [title]="t('same.take_this', 'Take this one')" [attr.aria-label]="t('same.lost', 'Not kept: {value}', { value: said(recs()[1 - from], row.f) })" (click)="pick(row.f.name, recs()[1 - from]['id'])"><span class="sp-mark" [class.b]="1 - from">{{ 2 - from }}</span><s class="sp-x">{{ empty(recs()[1 - from], row.f) ? t('same.empty', 'Empty') : said(recs()[1 - from], row.f) }}</s><span class="sp-take">{{ t('same.take_this', 'Take this one') }}</span>@if (rather(row.f.name, recs()[1 - from]['id']); as w) {<span class="sp-rather">{{ w }}</span>}</button>
                  }
                } @else {
                  <span class="sp-a still">@if (from >= 0) {<span class="sp-mark" [class.b]="from">{{ from + 1 }}</span>}<span class="sp-x">@if (empty(recs()[max(from, 0)], row.f)) {<span class="meta">Empty</span>} @else {<crm-value [object]="object()" [field]="row.f" [rec]="recs()[max(from, 0)]" [plain]="true" [long]="true" />}</span></span>
                }
              </dd>
            </div>
          }
        </dl>
      </section>

      <button type="button" class="sp-cmp" [attr.aria-expanded]="compare()" (click)="compare.set(!compare())"><crm-i [m]="compare() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ t('same.compare', 'Compare all fields') }}</button>
      @if (compare()) {
      @for (row of open(); track row.f.name) {
        <span class="sp-l" [class.hit]="row.hit" [class.lit]="row.differs">{{ row.f.label }}</span>
        @for (r of recs(); track r['id']; let s = $index) {
          @if (row.differs) {
            <button type="button" class="sp-v" [class.sb]="s" [class.hit]="row.hit" [class.win]="picks()[row.f.name] === r['id']" [class.lose]="picks()[row.f.name] !== r['id']"
              [attr.aria-pressed]="picks()[row.f.name] === r['id']" [attr.aria-label]="row.f.label + ': ' + said(r, row.f) + (picks()[row.f.name] === r['id'] ? ', kept' : ', take this one')"
              [title]="picks()[row.f.name] === r['id'] ? why(row.f.name) + ': ' + said(r, row.f) : said(r, row.f)" (click)="pick(row.f.name, r['id'])">
              <span class="sp-x">@if (empty(r, row.f)) {<span class="meta">Empty</span>} @else {<crm-value [object]="object()" [field]="row.f" [rec]="r" [plain]="true" [long]="true" />}</span>
              @if (picks()[row.f.name] === r['id']) {<crm-i m="done" [s]="14" [b]="true" />}
            </button>
          } @else {
            <span class="sp-v same" [class.sb]="s" [class.hit]="row.hit" [class.win]="source(row) === s" [title]="said(r, row.f)">
              <span class="sp-x">@if (empty(r, row.f)) {<span class="meta">Empty</span>} @else {<crm-value [object]="object()" [field]="row.f" [rec]="r" [plain]="true" [long]="true" />}</span>
            </span>
          }
        }
      }
      @if (agree().length) {
        <button type="button" class="sp-more" [attr.aria-expanded]="unfolded()" (click)="unfolded.set(!unfolded())">
          <crm-i [m]="unfolded() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ t('same.agree', '{n, plural, one {# field the same} other {# fields the same}}', { n: agree().length }) }}
        </button>
      }
      }
    </div>
  `,
})
export class SamePair {
  readonly object = input.required<string>();
  readonly recs = input.required<Rec[]>();
  readonly plan = input.required<MergePlan>();
  /** The fields the rule matched them on. */
  readonly matched = input<string[]>([]);
  /** The record that stays. */
  readonly keep = model.required<number>();
  /** For each field that differs, the record whose value the merge takes. */
  readonly picks = model.required<Record<string, number>>();
  protected readonly api = inject(Api);
  protected readonly called = called;
  protected readonly t = t;
  protected readonly max = Math.max;
  protected readonly name = `sp-${++pairs}`;
  protected readonly unfolded = signal(false);
  /** Whether a phone's chips say what they count. */
  protected readonly named = signal(false);
  /** The two side by side, a row a field: behind one press, since the result above already is the whole picture. */
  protected readonly compare = signal(false);
  /** The fields whose value a person picked: they keep it when the other record is made the one that stays. */
  private readonly touched = new Set<string>();
  constructor() {
    // Each pair opens as the first did: folded, and nothing picked by hand.
    effect(() => {
      this.recs();
      untracked(() => (this.compare.set(false), this.unfolded.set(false), this.touched.clear()));
    });
  }

  /** Matched first, then what differs, then the rest, each in the record's own order. */
  protected readonly rows = computed(() => {
    const o = this.api.object(this.object())!, [a, b] = this.recs(), differ = new Set(this.plan().fields.map(f => f.name));
    const shown = (f: Field) => !o.hidden.includes(f.name) && (differ.has(f.name) || this.matched().includes(f.name) || (known.includes(f.name) && (a[f.name] ?? b[f.name]) != null));
    const rank = (f: Field) => (this.matched().includes(f.name) ? 0 : differ.has(f.name) ? 1 : 2);
    return o.fields.filter(shown).sort((x, y) => rank(x) - rank(y)).map(f => ({ f, differs: differ.has(f.name), hit: this.matched().includes(f.name), agree: !differ.has(f.name) && this.said(a, f) === this.said(b, f) }));
  });
  /** The fields they agree on and weren't matched on: folded. */
  protected readonly agree = computed(() => this.rows().filter(r => r.agree && !r.hit));
  protected readonly open = computed(() => this.rows().filter(r => this.unfolded() || !r.agree || r.hit));
  protected readonly label = computed(() => this.recs().map(r => called(r['name'])).join(' and '));

  protected readonly stayer = computed(() => called(this.recs().find(r => r['id'] === this.keep())?.['name']));
  /** The name the record that stays will have once merged: its own, or the one taken from the other. */
  static nameAfter(recs: Rec[], keep: number, picks: Record<string, number>): string {
    const take = (f: string) => recs.find(r => r['id'] === (picks[f] ?? keep))![f];
    if ('name' in picks) return called(take('name'));
    if ('first_name' in picks || 'last_name' in picks) return called([take('first_name'), take('last_name')].filter(Boolean).join(' '));
    return called(recs.find(r => r['id'] === keep)!['name']);
  }
  protected readonly stayN = computed(() => this.recs().findIndex(r => r['id'] === this.keep()) + 1);
  protected pick(field: string, id: number) {
    this.touched.add(field);
    this.picks.update(p => ({ ...p, [field]: id }));
  }
  /** Another record made the one that stays: it keeps its own values, except those picked by hand. */
  protected stay(id: number) {
    this.keep.set(id);
    this.picks.update(p => ({ ...planned(this.plan(), id), ...Object.fromEntries([...this.touched].map(f => [f, p[f]])) }));
  }
  /** Why the other's value may be the one to take, said beside it: changed more lately, and in which record by its number, or at the account's own domain. */
  protected rather(field: string, id: number) {
    const f = this.plan().fields.find(x => x.name === field);
    if (!f || (f.why !== 'recent' && f.why !== 'work') || (f.from === 'keep' ? this.plan().keep_id : this.plan().lose_id) !== id) return '';
    return f.why === 'recent' ? t('same.rather_recent_in', 'changed last, in record {n}', { n: this.recs().findIndex(r => r['id'] === id) + 1 }) : t('same.rather_work', 'at the account’s own domain');
  }
  /** Which of the two a value of the result comes from (-1: they agree): the pick where they differ, else the one that stays keeps its own. */
  protected source(row: { f: Field; differs: boolean; agree: boolean }) {
    return row.agree ? -1 : this.recs().findIndex(r => r['id'] === (row.differs ? this.picks()[row.f.name] : this.keep()));
  }
  protected both(field: string) { return !!this.plan().fields.find(f => f.name === field)?.keeps_both; }
  protected hangs(id: number): Hanging[] { return this.plan().hangs[id === this.plan().keep_id ? 0 : 1] ?? []; }
  protected glyph(h: Hanging) { return h.object === 'file' ? 'attach' : h.object === 'tag' ? 'link' : glyphFor(h.object); }
  protected empty(r: Rec, f: Field) { const v = r[f.name]; return v == null || v === '' || (Array.isArray(v) && !v.length); }
  protected said(r: Rec, f: Field) { return this.empty(r, f) ? 'empty' : String(r[f.name + '.name'] ?? r[f.name]); }
  protected added(r: Rec) { return `Added ${when(r['created_at'])}`; }
  /** Why the merge takes a value by itself, said in the winner's tooltip. */
  protected why(field: string) {
    const w = this.plan().fields.find(f => f.name === field)?.why;
    return w === 'empty' ? 'The other is empty' : w === 'recent' ? 'Changed more lately' : w === 'source' ? 'From the system the rule trusts' : w === 'work' ? t('same.why_work', 'At the account’s own domain') : 'Kept';
  }
}

/**
 * For each field that differs, the record whose value the merge starts with: the one that stays
 * keeps its own, and takes the other's where it has none, or where the rule that paired them
 * trusts the system the other came from.
 */
export function planned(plan: MergePlan, keep = plan.keep_id): Record<string, number> {
  const other = keep === plan.keep_id ? plan.lose_id : plan.keep_id, none = (v: unknown) => v == null || v === '' || (Array.isArray(v) && !v.length);
  return Object.fromEntries(plan.fields.map(f => {
    if (f.why === 'source') return [f.name, f.from === 'keep' ? plan.keep_id : plan.lose_id];
    return [f.name, none(keep === plan.keep_id ? f.keep_value : f.lose_value) ? other : keep];
  }));
}

/** What the merge is told each field holds: the picked record's value. */
export function chosen(plan: MergePlan, recs: Rec[], picks: Record<string, number>): Rec {
  return Object.fromEntries(plan.fields.map(f => [f.name, recs.find(r => r['id'] === picks[f.name])?.[f.name] ?? null]));
}

