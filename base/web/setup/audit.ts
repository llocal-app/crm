import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../api';
import { doer, isoDay, timeOf, toDate, today, when } from '../format';
import { Agent, Face, Glyph, Steps, Tile, Was } from '../marks/marks';
import { t } from '../i18n';
import { AuditLine, AuditParts, SetupApi, stepsSaid } from './api';
import { Told, area, tell } from './tell';

// One person's changes of one thing within a minute are told as one, unless the later undid the earlier.
function fold(lines: AuditLine[]): AuditLine[] {
  const out: AuditLine[] = [];
  for (const l of lines) {
    const last = out.at(-1), d = l.detail as Rec | null, ld = last?.detail as Rec | null;
    if (last && l.operation === 'changed' && last.operation === 'changed' && last.area === l.area && last.target === l.target && last['user_id.name'] === l['user_id.name'] &&
      Date.parse(last.changed_at) - Date.parse(l.changed_at) < 60_000 && d && ld && 'was' in d && 'now' in ld) {
      if (JSON.stringify(d['was']) !== JSON.stringify(ld['now'])) {
        out[out.length - 1] = { ...last, detail: { ...ld, was: d['was'] } };
        continue;
      }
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
      @if (parts(); as p) {@if (p.areas.length) {
        <select class="au-part" [attr.aria-label]="t('audit.by', 'By')" (change)="narrow({ by: $any($event.target).value })"><option value="">{{ t('audit.everyone', 'Everyone') }}</option>@for (x of p.people; track x.id) {<option [value]="x.id" [selected]="asked().by === '' + x.id">{{ x.name }}</option>}</select>
        <select class="au-part" [attr.aria-label]="t('audit.which', 'Which part of Setup')" (change)="narrow({ area: $any($event.target).value })"><option value="">{{ t('audit.all_setup', 'All of Setup') }}</option>@for (a of p.areas; track a) {<option [value]="a" [selected]="asked().area === a">{{ area(a)?.label() ?? a }}</option>}</select>
        <select class="au-part" [attr.aria-label]="t('audit.when', 'When')" (change)="within($any($event.target).value)">@for (w of withins; track w[0]) {<option [value]="w[0]" [selected]="span() === w[0]">{{ w[1] }}</option>}</select>
        @if (span() === 'between') {<span class="au-days"><input type="date" [attr.aria-label]="t('filters.on_or_after', 'On or after')" [value]="asked().from" (change)="narrow({ from: $any($event.target).value })" /><input type="date" [attr.aria-label]="t('filters.on_or_before', 'On or before')" [value]="asked().to" (change)="narrow({ to: $any($event.target).value })" /></span>}
        <a class="btn quiet icon" [href]="'/api/setup/audit.csv?' + query()" download [attr.aria-label]="t('list.export', 'Export to CSV')" [title]="t('list.export', 'Export to CSV')"><app-i m="export" [s]="18" /></a>
      }}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('audit.failed', 'The audit trail didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!lines()) {
      <div role="status" [attr.aria-label]="t('common.loading', 'Loading')"><p class="au-day"><span class="skel" style="width:48px"></span></p><div class="sheet">@for (r of [0, 1, 2, 3]; track r) {<div class="skel-r"><span class="skel sq round"></span><span class="skel" [style.width.%]="30 + r * 7"></span><span class="grow"></span><span class="skel" style="width:44px"></span></div>}</div></div>
    } @else if (!lines()!.length && !narrowed()) {
      <div class="state"><span class="lg"><app-i m="history" [s]="24" /></span><h2>{{ t('setup.tile.no_changes', 'No changes yet') }}</h2><p>{{ t('audit.none_why', 'Every change to Setup is kept here: who, what and when.') }}</p></div>
    } @else {
      @for (d of days(); track d.day) {
        <h2 class="au-day">{{ d.day }}</h2>
        <ul class="sheet audit">
          @for (x of d.lines; track x.l.id) {
            <li [class.open]="open() === x.l.id">
              @if (x.l.through) {<app-agent [title]="t('audit.through', 'Through {agent}', { agent: doer(x.l.through) })" />} @else {<app-face [name]="x.l['user_id.name']" size="sm" />}
              <div class="au-t">
                <p><b>{{ x.l['user_id.name'] ? by(x.l) : doer(x.l.through) || by(x.l) }}</b> {{ x.t.verb }}
                  @if (x.t.link) {<a class="rchip" [routerLink]="x.t.link" [queryParams]="x.t.query">@if (x.t.object) {<app-tile [object]="x.t.object" size="xs" />} @else if (x.t.glyph) {<app-i [m]="x.t.glyph" [s]="14" />}<span>{{ x.t.thing }}</span></a>} @else {@if (x.t.glyph) {<app-i [m]="x.t.glyph" [s]="14" />}<b>{{ x.t.thing }}</b>}
                  @if (x.t.where) {<span class="meta">{{ x.t.where }}</span>}
                  @if (x.l.through && x.l['user_id.name']) {<span class="meta">{{ t('audit.through_low', 'through {agent}', { agent: doer(x.l.through) }) }}</span>}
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
        <div class="state"><h2>{{ t('audit.none_like', 'No changes like that') }}</h2><button type="button" class="btn" (click)="span.set(''); narrow({ by: '', area: '', from: '', to: '' })">{{ t('audit.show_all', 'Show all') }}</button></div>
      }
      @if (more()) {<button type="button" class="btn au-more" (click)="load(lines()!.at(-1)!.id)">{{ t('common.earlier', 'Earlier') }}</button>}
    }
  `,
})
export class SetupAudit {
  protected readonly t = t;
  protected readonly doer = doer;
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly area = area;
  protected readonly stepsSaid = stepsSaid;
  protected readonly lines = signal<AuditLine[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly more = signal(false);
  protected readonly parts = signal<AuditParts | undefined>(undefined);
  protected readonly asked = signal({ by: '', area: '', from: '', to: '' });
  protected readonly span = signal('');
  protected readonly open = signal(0);
  protected readonly withins: [string, string][] = [['', t('audit.any_time', 'Any time')], ['1', t('span.today', 'Today')], ['7', t('span.last_7_days', 'Last 7 days')], ['30', t('span.last_30_days', 'Last 30 days')], ['between', t('audit.between', 'Between…')]];
  protected readonly query = computed(() => new URLSearchParams(Object.entries(this.asked()).filter(([, value]) => value)).toString());
  protected readonly narrowed = computed(() => !!this.query());

  protected readonly days = computed(() => {
    const out: { day: string; lines: { l: AuditLine; t: Told }[] }[] = [];
    for (const l of fold(this.lines() ?? [])) {
      const day = when(isoDay(toDate(l.changed_at)));
      if (out.at(-1)?.day !== day) out.push({ day, lines: [] });
      out.at(-1)!.lines.push({ l, t: tell(l, this.api) });
    }
    return out;
  });

  constructor() {
    if (!this.api.browser) return;
    this.load();
    this.setup.auditParts().then(parts => this.parts.set(parts), () => {});
  }

  protected narrow(by: Partial<Record<'by' | 'area' | 'from' | 'to', string>>) {
    this.asked.update(asked => ({ ...asked, ...by }));
    this.lines.set(undefined);
    this.load();
  }
  protected within(days: string) {
    this.span.set(days);
    if (days !== 'between') this.narrow({ from: days && today(1 - +days), to: '' });
  }

  protected by(l: AuditLine) { return l['user_id.name'] ?? t('audit.someone', 'Someone gone'); }
  protected readonly time = timeOf;

  protected async load(before = 0) {
    this.failed.set('');
    try {
      const asked = this.query(), got = await this.setup.audit(asked, before);
      if (asked !== this.query()) return;
      this.lines.set(before ? [...this.lines()!, ...got] : got);
      this.more.set(got.length === 100);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
}
