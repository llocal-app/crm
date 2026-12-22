import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../api';
import { first, isoDay, timeOf, when } from '../format';
import { Agent, Face, Glyph, Steps, Tile, Was } from '../marks/marks';
import { t } from '../i18n';
import { AuditLine, SetupApi, stepsSaid } from './api';
import { Told, area, tell } from './tell';

function fold(lines: AuditLine[]): AuditLine[] {
  const out: AuditLine[] = [];
  for (const l of lines) {
    const last = out.at(-1), d = l.detail as Rec | null, ld = last?.detail as Rec | null;
    if (last && l.operation === 'changed' && last.operation === 'changed' && last.area === l.area && last.target === l.target && last['user_id.name'] === l['user_id.name'] &&
      Date.parse(last.changed_at) - Date.parse(l.changed_at) < 60_000 && d && ld && 'was' in d && 'now' in ld) {
      out[out.length - 1] = { ...last, detail: { ...ld, was: d['was'] }, folded: true };
      continue;
    }
    out.push(l);
  }
  return out;
}


@Component({
  selector: 'app-setup-audit',
  imports: [Agent, Face, Glyph, RouterLink, Steps, Tile, Was],
  template: `
    <header class="su-head"><h1>{{ t('setup.page.audit', 'Audit trail') }}</h1><span class="grow"></span>
      @if (lines()?.length) {
        <span class="au-who" role="group" [attr.aria-label]="t('audit.by', 'By')">
          <span class="meta">{{ t('audit.by', 'By') }}</span>
          <button type="button" class="au-p" [class.on]="!who()" [attr.aria-pressed]="!who()" (click)="who.set('')">{{ t('audit.everyone', 'Everyone') }}</button>
          @for (p of people(); track p) {<button type="button" class="au-p" [class.on]="who() === p" [attr.aria-pressed]="who() === p" [attr.aria-label]="t('audit.only_one', 'Only {person}', { person: p })" [title]="p" (click)="who.set(who() === p ? '' : p)"><app-face [name]="p" size="sm" /><span>{{ first(p) }}</span></button>}
        </span>
        <select class="au-part" [attr.aria-label]="t('audit.which', 'Which part of Setup')" (change)="part.set($any($event.target).value)"><option value="">{{ t('audit.all_setup', 'All of Setup') }}</option>@for (a of areas(); track a) {<option [value]="a" [selected]="part() === a">{{ area(a)?.label() ?? a }}</option>}</select>
        <select class="au-part" [attr.aria-label]="t('audit.when', 'When')" (change)="within.set(+$any($event.target).value)">@for (w of withins; track w[0]) {<option [value]="w[0]" [selected]="within() === w[0]">{{ w[1] }}</option>}</select>
      }
    </header>
    @if (who(); as w) {<p class="au-only meta" role="status">{{ t('audit.only', 'Only {person}’s changes are shown', { person: w }) }}<button type="button" class="btn quiet sm" (click)="who.set('')"><app-i m="close" [s]="14" />{{ t('audit.show_everyone', 'Show everyone’s') }}</button></p>}
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('audit.failed', 'The audit trail didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!lines()) {
      <div role="status" [attr.aria-label]="t('common.loading', 'Loading')"><p class="au-day"><span class="skel" style="width:48px"></span></p><div class="sheet">@for (r of [0, 1, 2, 3]; track r) {<div class="skel-r"><span class="skel sq round"></span><span class="skel" [style.width.%]="30 + r * 7"></span><span class="grow"></span><span class="skel" style="width:44px"></span></div>}</div></div>
    } @else if (!lines()!.length) {
      <div class="state"><span class="lg"><app-i m="history" [s]="24" /></span><h2>{{ t('setup.tile.no_changes', 'No changes yet') }}</h2><p>{{ t('audit.none_why', 'Every change to Setup is kept here: who, what and when.') }}</p></div>
    } @else {
      @for (d of days(); track d.day) {
        <h2 class="au-day">{{ d.day }}</h2>
        <ul class="sheet audit">
          @for (x of d.lines; track x.l.id) {
            <li [class.open]="open() === x.l.id">
              @if (x.l.through) {<app-agent [title]="t('audit.through', 'Through {agent}', { agent: x.l.through })" />} @else {<app-face [name]="x.l['user_id.name']" size="sm" />}
              <div class="au-t">
                <p><b>{{ by(x.l) }}</b> {{ x.t.verb }}
                  @if (x.t.link) {<a class="rchip" [routerLink]="x.t.link" [queryParams]="x.t.query">@if (x.t.object) {<app-tile [object]="x.t.object" size="xs" />} @else if (x.t.glyph) {<app-i [m]="x.t.glyph" [s]="14" />}<span>{{ x.t.thing }}</span></a>} @else {@if (x.t.glyph) {<app-i [m]="x.t.glyph" [s]="14" />}<b>{{ x.t.thing }}</b>}
                  @if (x.t.where) {<span class="meta">{{ x.t.where }}</span>}
                  @if (x.back) {<span class="meta">{{ t('audit.and_back', 'and back') }}</span>}
                  @if (x.l.through) {<span class="meta">{{ t('audit.through_low', 'through {agent}', { agent: x.l.through }) }}</span>}
                </p>
                @if (open() === x.l.id) {
                  <ul class="au-d">@for (c of x.t.changes; track c.what) {<li><span class="meta">{{ c.what }}</span>@if (c.steps) {<app-steps [can]="c.steps[0]" /><app-was [old]="stepsSaid(c.steps[0])"><app-steps [can]="c.steps[1]" />{{ stepsSaid(c.steps[1]) }}</app-was>} @else if (c.was === undefined) {<b>{{ c.now }}</b>} @else {<app-was [old]="c.was">{{ c.now }}</app-was>}</li>}</ul>
                }
              </div>
              <time class="meta" [attr.datetime]="x.l.changed_at">{{ time(x.l.changed_at) }}</time>
              @if (x.t.changes.length) {<button type="button" class="btn quiet icon au-x" [attr.aria-expanded]="open() === x.l.id" [attr.aria-label]="t('audit.what', 'What changed: {thing}', { thing: x.t.thing })" (click)="open.set(open() === x.l.id ? 0 : x.l.id)"><app-i m="opens" [s]="16" /></button>} @else {<span class="au-x"></span>}
            </li>
          }
        </ul>
      } @empty {
        <div class="state"><h2>{{ t('audit.none_like', 'No changes like that') }}</h2><button type="button" class="btn" (click)="who.set(''); part.set(''); within.set(0)">{{ t('audit.show_all', 'Show all') }}</button></div>
      }
      @if (more()) {<button type="button" class="btn au-more" (click)="load(lines()!.at(-1)!.id)">{{ t('common.earlier', 'Earlier') }}</button>}
    }
  `,
})
export class SetupAudit {
  protected readonly t = t;
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly area = area;
  protected readonly stepsSaid = stepsSaid;
  protected readonly lines = signal<AuditLine[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly more = signal(false);
  protected readonly who = signal('');
  protected readonly part = signal('');
  protected readonly within = signal(0);
  protected readonly open = signal(0);
  protected readonly withins: [number, string][] = [[0, t('audit.any_time', 'Any time')], [1, t('span.today', 'Today')], [7, t('span.last_7_days', 'Last 7 days')], [30, t('span.last_30_days', 'Last 30 days')]];

  protected readonly people = computed(() => [...new Set((this.lines() ?? []).map(l => this.by(l)))]);
  protected readonly first = first;
  protected readonly areas = computed(() => [...new Set((this.lines() ?? []).map(l => l.area))]);
  protected readonly days = computed(() => {
    const out: { day: string; lines: { l: AuditLine; t: Told; back: boolean }[] }[] = [];
    for (const l of fold(this.lines() ?? [])) {
      if ((this.who() && this.by(l) !== this.who()) || (this.part() && l.area !== this.part())) continue;
      if (this.within() && isoDay(new Date(l.changed_at)) < isoDay(new Date(Date.now() - (this.within() - 1) * 86_400_000))) continue;
      const day = when(isoDay(new Date(l.changed_at)));
      if (out.at(-1)?.day !== day) out.push({ day, lines: [] });
      const t = tell(l, this.api);
      out.at(-1)!.lines.push({ l, t, back: !!l.folded && !t.changes.length });
    }
    return out;
  });

  constructor() {
    if (this.api.browser) this.load();
  }

  protected by(l: AuditLine) { return l['user_id.name'] ?? t('audit.someone', 'Someone gone'); }
  protected readonly time = timeOf;

  protected async load(before = 0) {
    this.failed.set('');
    try {
      const got = await this.setup.audit(before);
      this.lines.set(before ? [...this.lines()!, ...got] : got);
      this.more.set(got.length === 100);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
}
