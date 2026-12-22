import { Component, ViewEncapsulation, computed, effect, inject, input, model, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field, Rec } from '../api';
import { t } from '../i18n';
import { Hanging, MergePlan, own } from './api';
import { called, list, when } from '../format';
import { Count, Face, Glyph, glyphFor } from '../marks/marks';
import { ValueOf } from '../list/value';

let pairs = 0;

@Component({
  selector: 'app-same-pair',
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
              <span class="meta">@if (!api.cat()?.alone && r['owner_id.name']) {<app-face [name]="r['owner_id.name']" size="sm" class="hide-phone" />{{ r['owner_id.name'] }} · }{{ added(r) }}</span>
            </span>
            <span class="sp-f" [class.moves]="r['id'] !== keep()" [class.named]="named()">
              @for (h of hangs(r['id']); track h.object + h.label) {
                <button type="button" class="sp-hg" [title]="r['id'] !== keep() ? t('same.moves', 'Moves to the one that stays') : h.label" [attr.aria-label]="t('same.hangs', '{what}: {n, number}', { what: h.label, n: h.count })" (click)="named.set(!named())">@if (r['id'] !== keep()) {<app-i m="then" [s]="12" [b]="true" />}<app-i [m]="glyph(h)" [s]="14" /><span class="sp-hl">{{ h.label }}</span><app-count [n]="h.count" /></button>
              } @empty {
                <span class="meta">{{ t('same.nothing_related', 'No related records') }}</span>
              }
            </span>
          </div>
        }
      </div>

      <section class="sp-after" [attr.aria-label]="t('same.after', 'As it will be')">
        <h3><app-i m="merge" [s]="16" />{{ t('same.after', 'As it will be') }}</h3>
        <p class="sp-says">{{ t('same.goes_into', 'Record {m} goes into record {n}, with all that hangs on it.', { n: stayN(), m: 3 - stayN() }) }}</p>
        <dl>
          @for (row of open(); track row.f.name) {
            @let from = source(row);
            <div [class.sp-hit]="row.hit" [class.sp-wide]="row.f.type === 'email' || row.f.type === 'url' || row.f.type === 'long_text'">
              <dt>{{ row.f.label }}</dt>
              <dd>
                @if (row.differs) {
                  <button type="button" class="sp-a" [title]="t('same.take_other', 'Take the other one')" [attr.aria-label]="t('same.after_value', '{field}: {value}, from {n}. Take the other one', { field: row.f.label, value: said(recs()[from], row.f), n: from + 1 })" (click)="pick(row.f.name, recs()[1 - from]['id'])">
                    <span class="sp-mark" [class.b]="from">{{ from + 1 }}</span><span class="sp-x">@if (empty(recs()[from], row.f)) {<span class="meta">{{ t('same.empty', 'Empty') }}</span>} @else {<app-value [object]="object()" [field]="row.f" [rec]="recs()[from]" [plain]="true" [long]="true" />}</span><app-i m="in-turn" [s]="14" class="sp-flip" />
                  </button>
                  @if (both(row.f.name) && !empty(recs()[1 - from], row.f)) {
                    <span class="sp-too"><span class="chip">{{ t('same.kept_too', '{kind, select, email {Kept as another address} other {Kept as another number}}', { kind: row.f.type === 'email' ? 'email' : 'phone' }) }}</span><span class="sp-mark" [class.b]="1 - from">{{ 2 - from }}</span><span class="sp-x">{{ said(recs()[1 - from], row.f) }}</span></span>
                  } @else {
                    <button type="button" class="sp-lost" [title]="t('same.take_this', 'Take this one')" [attr.aria-label]="t('same.lost', 'Not kept: {value}', { value: said(recs()[1 - from], row.f) })" (click)="pick(row.f.name, recs()[1 - from]['id'])"><span class="sp-mark" [class.b]="1 - from">{{ 2 - from }}</span><s class="sp-x">{{ empty(recs()[1 - from], row.f) ? t('same.empty', 'Empty') : said(recs()[1 - from], row.f) }}</s><span class="sp-take">{{ t('same.take_this', 'Take this one') }}</span>@if (rather(row.f.name, recs()[1 - from]['id']); as w) {<span class="sp-rather">{{ w }}</span>}</button>
                  }
                } @else {
                  <span class="sp-a still">@if (from >= 0) {<span class="sp-mark" [class.b]="from">{{ from + 1 }}</span>}<span class="sp-x">@if (empty(recs()[max(from, 0)], row.f)) {<span class="meta">{{ t('same.empty', 'Empty') }}</span>} @else {<app-value [object]="object()" [field]="row.f" [rec]="recs()[max(from, 0)]" [plain]="true" [long]="true" />}</span></span>
                }
              </dd>
            </div>
          }
        </dl>
      </section>

      <button type="button" class="sp-cmp" [attr.aria-expanded]="compare()" (click)="compare.set(!compare())"><app-i [m]="compare() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ t('same.compare', 'Compare all fields') }}</button>
      @if (compare()) {
      @for (row of open(); track row.f.name) {
        <span class="sp-l" [class.hit]="row.hit" [class.lit]="row.differs">{{ row.f.label }}</span>
        @for (r of recs(); track r['id']; let s = $index) {
          @if (row.differs) {
            <button type="button" class="sp-v" [class.sb]="s" [class.hit]="row.hit" [class.win]="picks()[row.f.name] === r['id']" [class.lose]="picks()[row.f.name] !== r['id']"
              [attr.aria-pressed]="picks()[row.f.name] === r['id']" [attr.aria-label]="t('same.cell', '{field}: {value}, {kept, select, yes {kept} other {take this one}}', { field: row.f.label, value: said(r, row.f), kept: picks()[row.f.name] === r['id'] ? 'yes' : 'no' })"
              [title]="picks()[row.f.name] === r['id'] ? why(row.f.name) + ': ' + said(r, row.f) : said(r, row.f)" (click)="pick(row.f.name, r['id'])">
              <span class="sp-x">@if (empty(r, row.f)) {<span class="meta">{{ t('same.empty', 'Empty') }}</span>} @else {<app-value [object]="object()" [field]="row.f" [rec]="r" [plain]="true" [long]="true" />}</span>
              @if (picks()[row.f.name] === r['id']) {<app-i m="done" [s]="14" [b]="true" />}
            </button>
          } @else {
            <span class="sp-v same" [class.sb]="s" [class.hit]="row.hit" [class.win]="source(row) === s" [title]="said(r, row.f)">
              <span class="sp-x">@if (empty(r, row.f)) {<span class="meta">{{ t('same.empty', 'Empty') }}</span>} @else {<app-value [object]="object()" [field]="row.f" [rec]="r" [plain]="true" [long]="true" />}</span>
            </span>
          }
        }
      }
      @if (agree().length) {
        <button type="button" class="sp-more" [attr.aria-expanded]="unfolded()" (click)="unfolded.set(!unfolded())">
          <app-i [m]="unfolded() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ t('same.agree', '{n, plural, one {# field the same} other {# fields the same}}', { n: agree().length }) }}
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
  readonly matched = input<string[]>([]);
  readonly keep = model.required<number>();
  readonly picks = model.required<Record<string, number>>();
  protected readonly api = inject(Api);
  protected readonly called = called;
  protected readonly t = t;
  protected readonly max = Math.max;
  protected readonly name = `sp-${++pairs}`;
  protected readonly unfolded = signal(false);
  protected readonly named = signal(false);
  protected readonly compare = signal(false);
  private readonly touched = new Set<string>();
  constructor() {
    effect(() => {
      this.recs();
      untracked(() => (this.compare.set(false), this.unfolded.set(false), this.touched.clear()));
    });
  }

  protected readonly rows = computed(() => {
    const o = this.api.object(this.object())!, [a, b] = this.recs(), differ = new Set(this.plan().fields.map(f => f.name));
    const shown = (f: Field) => !o.hidden.includes(f.name) && (differ.has(f.name) || this.matched().includes(f.name) || (own().shown.includes(f.name) && (a[f.name] ?? b[f.name]) != null));
    const rank = (f: Field) => (this.matched().includes(f.name) ? 0 : differ.has(f.name) ? 1 : 2);
    return o.fields.filter(shown).sort((x, y) => rank(x) - rank(y)).map(f => ({ f, differs: differ.has(f.name), hit: this.matched().includes(f.name), agree: !differ.has(f.name) && this.said(a, f) === this.said(b, f) }));
  });
  protected readonly agree = computed(() => this.rows().filter(r => r.agree && !r.hit));
  protected readonly open = computed(() => this.rows().filter(r => this.unfolded() || !r.agree || r.hit));
  protected readonly label = computed(() => list(this.recs().map(r => called(r['name']))));

  protected readonly stayer = computed(() => called(this.recs().find(r => r['id'] === this.keep())?.['name']));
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
  protected stay(id: number) {
    this.keep.set(id);
    this.picks.update(p => ({ ...planned(this.plan(), id), ...Object.fromEntries([...this.touched].map(f => [f, p[f]])) }));
  }
  protected rather(field: string, id: number) {
    const f = this.plan().fields.find(x => x.name === field);
    if (!f || (f.why !== 'recent' && f.why !== 'work') || (f.from === 'keep' ? this.plan().keep_id : this.plan().lose_id) !== id) return '';
    return f.why === 'recent' ? t('same.rather_recent_in', 'changed last, in record {n}', { n: this.recs().findIndex(r => r['id'] === id) + 1 }) : own().workIn();
  }
  protected source(row: { f: Field; differs: boolean; agree: boolean }) {
    return row.agree ? -1 : this.recs().findIndex(r => r['id'] === (row.differs ? this.picks()[row.f.name] : this.keep()));
  }
  protected both(field: string) { return !!this.plan().fields.find(f => f.name === field)?.keeps_both; }
  protected hangs(id: number): Hanging[] { return this.plan().hangs[id === this.plan().keep_id ? 0 : 1] ?? []; }
  protected glyph(h: Hanging) { return h.object === 'file' ? 'attach' : h.object === 'tag' ? 'link' : glyphFor(h.object); }
  protected empty(r: Rec, f: Field) { const v = r[f.name]; return v == null || v === '' || (Array.isArray(v) && !v.length); }
  protected said(r: Rec, f: Field) { return this.empty(r, f) ? t('same.empty_word', 'empty') : String(r[f.name + '.name'] ?? r[f.name]); }
  protected added(r: Rec) { return t('same.added', 'Added {when}', { when: when(r['created_at']) }); }
  protected why(field: string) {
    const w = this.plan().fields.find(f => f.name === field)?.why;
    return w === 'empty' ? t('same.why_empty', 'The other is empty') : w === 'recent' ? t('same.why_recent', 'Changed more lately') : w === 'source' ? t('same.why_source', 'From the system the rule trusts') : w === 'work' ? own().work() : t('same.kept', 'Kept');
  }
}

export function planned(plan: MergePlan, keep = plan.keep_id): Record<string, number> {
  const other = keep === plan.keep_id ? plan.lose_id : plan.keep_id, none = (v: unknown) => v == null || v === '' || (Array.isArray(v) && !v.length);
  return Object.fromEntries(plan.fields.map(f => {
    if (f.why === 'source') return [f.name, f.from === 'keep' ? plan.keep_id : plan.lose_id];
    return [f.name, none(keep === plan.keep_id ? f.keep_value : f.lose_value) ? other : keep];
  }));
}

export function chosen(plan: MergePlan, recs: Rec[], picks: Record<string, number>): Rec {
  return Object.fromEntries(plan.fields.map(f => [f.name, recs.find(r => r['id'] === picks[f.name])?.[f.name] ?? null]));
}

