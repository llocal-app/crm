import { Component, ViewEncapsulation, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Rec } from '../../base/api';
import { num } from '../../base/format';
import { t } from '../../base/i18n';
import { Glyph, Score, Tile } from '../../base/marks/marks';
import { Pop } from '../../base/marks/pop';
import type { NextAct } from '../../base/record/api';
import { Doing } from '../../base/record/kind';
import { Match } from '../../sales-api';
import { Convert } from '../convert';
import { Filled } from './enrich';
import { Person } from './person';

@Component({
  selector: 'app-lead-heat',
  encapsulation: ViewEncapsulation.None,
  styles: `
@media (max-width:639.98px){.hd:has(.pm-heat) .hd-strip .heat{display:none}}
@media (max-width:639.98px){.pm-heat{display:inline-flex;align-items:center;gap:6px}}
button.heat,button.pm-heat{font:inherit;color:inherit;cursor:pointer;border-radius:10px;padding-inline:4px;margin-inline:-4px}
@media (hover:hover){button.heat:hover,button.pm-heat:hover{background:var(--wash)}}
@media (pointer:coarse){button.pm-heat{min-height:var(--tap)}}
app-lead-heat>app-pop{display:contents}
.heatpop{min-width:220px}
.heat-t{display:flex;align-items:center;gap:8px;margin:0 0 8px}
.heat-r{display:grid;gap:4px;margin:0;padding:0;list-style:none;font-size:var(--m)}
.heat-r li{display:flex;justify-content:space-between;gap:16px;color:var(--ink-soft)}
.heat-r b{font-variant-numeric:tabular-nums;color:var(--ink)}`,
  imports: [Pop, Score],
  host: { style: 'display:contents' },
  template: `
    @if (kind().heat(); as h) {
      <button type="button" class="fx" [class.heat]="!mini()" [class.pm-heat]="mini()" #b aria-haspopup="dialog" [attr.aria-label]="h.label" (click)="why.toggle(b)">@if (h.score != null) {<app-score [n]="h.score" />} @else {<span class="meta">{{ h.why }}</span>}<b>{{ h.word }}</b>@if (h.score != null) {<span class="meta">{{ t('record.scores', 'scores {n, number}', { n: h.score }) }}</span>}</button>
      <app-pop #why look="pop heatpop" [role]="'dialog'" [label]="t('record.score_why', 'What the score is')" align="right">
        <p class="heat-t">@if (h.score != null) {<app-score [n]="h.score" />}<b>{{ h.word }}</b>@if (h.score != null) {<span class="meta">{{ t('record.score_of', '{n, number} of 100', { n: h.score }) }}</span>}</p>
        @if (h.reasons.length) {
          <ul class="heat-r">@for (x of h.reasons; track x.name) {<li><span>{{ x.name }}</span><b>{{ x.points > 0 ? '+' : '' }}{{ num(x.points) }}</b></li>}</ul>
        } @else {<p class="meta">{{ h.why }}</p>}
      </app-pop>
    }
  `,
})
class Heat {
  readonly kind = input.required<Lead>();
  readonly mini = input(false);
  protected readonly t = t;
  protected readonly num = num;
}

@Component({
  selector: 'app-lead-matches',
  encapsulation: ViewEncapsulation.None,
  styles: `
.match{display:flex;align-items:center;gap:var(--space-3);padding:12px var(--pad)}
.match>.i{color:var(--ink-mute)}
.m-t{display:grid;flex:1;min-width:0}
.match .meta{color:var(--warn);font-weight:var(--weight-medium)}`,
  imports: [Glyph, RouterLink, Tile],
  host: { style: 'display:contents' },
  template: `@for (m of kind().matches(); track m.id) {<a [class]="'card match ' + at()" [routerLink]="['/o', m.object, m.id]"><app-tile [object]="m.object" /><span class="m-t"><b>{{ m.name }}</b><span class="meta">{{ t('lead.match', 'Possible match · {why}', { why: why(m) }) }}</span></span><app-i m="go" [s]="14" [b]="true" /></a>}`,
})
class Matches {
  readonly kind = input.required<Lead>();
  readonly at = input.required<string>();
  protected readonly t = t;
  protected why({ why }: Match) {
    return why === 'domain' ? t('lead.same_domain', 'same domain') : why === 'name' ? t('lead.same_name', 'same name') : why === 'email' ? t('lead.same_email', 'same email') : why === 'contact' ? t('lead.named_on', 'named on the lead') : why;
  }
}

export class Lead extends Person {
  override readonly head = Heat;
  override readonly above = Matches;
  override readonly foot = Convert;
  readonly filled = new Filled(this.page, () => this.page.rec()!['company'] ?? this.page.title());
  readonly converting = signal(false);
  readonly matches = signal<Match[]>([]);
  private readonly score = signal<{ score: number; rating: string; reasons: { name: string; points: number }[] } | undefined>(undefined);

  override async load(rec: Rec) {
    const id = rec['id'];
    const [score, offer] = await Promise.all([this.api.field('lead', 'score') ? this.sales.score(id) : undefined, rec['converted_at'] ? undefined : this.sales.convertOffer(id)]);
    return () => { this.score.set(score); this.matches.set([...(offer?.accounts ?? []), ...(offer?.contacts ?? [])]); };
  }

  heat() {
    const sc = this.score(), rating = this.saying(['rating'])[0];
    if (sc && (sc.score || sc.reasons.length)) return { word: sc.rating, score: sc.score, reasons: sc.reasons, why: '', label: t('record.score_label', '{word}, scores {n, number}. What earned it', { word: sc.rating, n: sc.score }) };
    return rating ? { word: rating, score: undefined, reasons: [], why: t('record.rating', 'Rating'), label: t('record.rating_label', 'Rating: {word}', { word: rating }) } : undefined;
  }
  override quiet() { return { ...super.quiet(), text: this.saying(['title', 'company']).join(', ') }; }
  override known() {
    const heat = this.heat();
    return [...super.known(), ...(heat ? ['rating'] : []), ...(heat?.score != null ? ['score'] : [])];
  }
  override spark(field: string) { return this.filled.spark(field); }
  override step(act: NextAct) { return act.kind === 'convert' && act.can_run ? { word: t('lead.convert', 'Convert'), run: () => this.converting.set(true) } : undefined; }
  override busy() { return this.converting(); }
  protected override fills(): Doing[] { return this.page.may() && !this.page.ended() ? [this.filled.doing()] : []; }
}
