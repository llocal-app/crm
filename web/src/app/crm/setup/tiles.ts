import { Component, ViewEncapsulation, computed, inject, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../../base/api';
import { hourSpan, span, zoneLabel } from '../../base/format';
import { t } from '../../base/i18n';
import { Add, Glyph, Tile } from '../../base/marks/marks';
import { LinkMark } from '../../base/marks/marks-setup';
import { Policy, Support, mailStands } from '../support';
import { CrmSetup, banded, columns } from './api';

@Component({
  selector: 'app-setup-sales-tiles',
  imports: [Add, Glyph, RouterLink, Tile],
  host: { style: 'display:contents' },
  template: `
    <section class="card su-t">
      <h2><a routerLink="/setup/scoring"><app-i m="chart-bars" [s]="18" />{{ t('setup.page.scoring', 'Lead scoring') }}</a></h2>
      <div class="su-p">
        @if (scoring.error()) {
          <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="scoring.reload()">{{ t('common.try_again', 'Try again') }}</button></span>
        } @else if (shape(); as s) {
          @if (s.on) {
            <span class="su-sc"><span class="su-hist" role="img" [attr.aria-label]="t('setup.tile.bands', '{hot} hot, {warm} warm, {cold} cold', s.bands)">@for (c of s.columns; track $index) {<i [class]="c.band" [style.height.%]="c.h"></i>}</span>
              <span class="su-ax" aria-hidden="true">@for (m of s.marks; track m.n) {<small [style.left.%]="m.at">{{ m.n }}</small>}</span></span>
            <p class="su-n"><span><b>{{ s.bands.hot }}</b> {{ t('setup.tile.hot', 'hot') }}</span><span><b>{{ s.bands.warm }}</b> {{ t('setup.tile.warm', 'warm') }}</span><span><b>{{ s.bands.cold }}</b> {{ t('setup.tile.cold', 'cold') }}</span></p>
          } @else {
            <app-add>{{ t('audit.part_rules', 'Rules') }}</app-add>
          }
        } @else {
          <span class="su-hist bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (h of [30, 80, 100, 60, 40, 20, 10]; track h) {<i class="skel" [style.height.%]="h"></i>}</span>
        }
      </div>
    </section>
    <section class="card su-t">
      <h2><a routerLink="/setup/forms"><app-i m="web" [s]="18" />{{ t('setup.page.forms', 'Forms') }}</a></h2>
      <div class="su-p">
        @if (forms.error()) {
          <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="forms.reload()">{{ t('common.try_again', 'Try again') }}</button></span>
        } @else if (forms.value(); as all) {
          @for (f of all.slice(0, 3); track f.id) {<span class="rchip" [class.calm]="!f.is_active"><app-tile [object]="f.object" size="xs" /><span>{{ f.name }}</span></span>} @empty {<app-add>{{ t('setup.tile.form', 'Form') }}</app-add>}
          @if (all.length) {<p class="su-n"><b>{{ live() }}</b> {{ t('setup.tile.on_site', 'on your site') }}</p>}
        } @else {
          <span class="skel" style="width:60%"></span>
        }
      </div>
    </section>
  `,
})
export class SalesTiles {
  private readonly api = inject(Api);
  private readonly setup = inject(CrmSetup);
  protected readonly t = t;
  protected readonly scoring = resource({ params: () => (this.api.cat() ? true : undefined), loader: async () => { const rules = await this.setup.scoring(); return { rules, spread: await this.setup.spread(rules.rules) }; } });
  protected readonly forms = resource({ params: () => (this.api.cat() ? true : undefined), loader: () => this.setup.forms() });
  protected readonly live = computed(() => this.forms.value()!.filter(f => f.is_active).length);
  protected readonly shape = computed(() => {
    const got = this.scoring.value();
    if (!got) return undefined;
    const { warm, hot, rules } = got.rules, all = columns(got.spread, 10, Math.max(100, hot + 20)), most = Math.max(1, ...all), n = all.length * 10;
    return {
      on: rules.some(r => r.is_active), bands: banded(got.spread, warm, hot), marks: [warm, hot].map(x => ({ n: x, at: (x / n) * 100 })),
      columns: all.map((x, i) => ({ h: x ? Math.max(6, (x / most) * 100) : 2, band: i * 10 >= hot ? 'hot' : i * 10 >= warm ? 'warm' : 'cold' })),
    };
  });
}

@Component({
  selector: 'app-setup-support-tiles',
  styles: `
.st-p{display:grid;grid-template-columns:minmax(0,auto) minmax(0,1fr);align-items:center;gap:2px 10px;width:100%}
.st-p .meta{grid-column:1 / -1}
.su-t:has(.st-h){min-width:0}
.su-p:has(.st-h){grid-template-columns:minmax(0,1fr)}
.st-h{display:grid;width:100%;min-width:0}
.st-h b,.st-h .meta{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.st-b{position:relative;height:8px;border-radius:4px;background:var(--wash-strong)}
.st-b i{position:absolute;inset:0 auto 0 0;border-radius:4px;background:var(--accent-line)}
.st-b i:first-child{z-index:1;background:var(--accent-fill)}
`,
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Glyph, LinkMark, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @if (api.object('case')) {
    <section class="card su-t">
      <h2><a routerLink="/setup/promises"><app-i m="promise" [s]="18" />{{ t('audit.part_sla', 'Response times') }}</a></h2>
      <div class="su-p">
        @if (promises.value(); as all) {
          @for (p of all.slice(0, 3); track p.id) {
            <span class="st-p" [class.calm]="!p.is_active"><b>{{ p.name }}</b><span class="st-b" role="img" [attr.aria-label]="said(p)"><i [style.width.%]="len(p.first_reply_minutes)"></i><i class="solve" [style.width.%]="len(p.resolution_minutes)"></i></span><span class="meta">{{ said(p) }}</span></span>
          } @empty {
            <app-add>{{ t('setup.tile.promise', 'Promise') }}</app-add>
          }
        } @else {
          <span class="skel" style="width:70%"></span><span class="skel" style="width:50%"></span>
        }
      </div>
    </section>
    <section class="card su-t">
      <h2><a routerLink="/setup/hours"><app-i m="date" [s]="18" />{{ t('setup.page.hours', 'Business hours') }}</a></h2>
      <div class="su-p">
        @if (schedules.value(); as all) {
          @for (s of all.slice(0, 3); track s.id) {
            <span class="st-h"><b>{{ s.name }}</b><span class="meta">{{ s.is_default ? t('setup.hours_default_in', 'Default · {zone}', { zone: zone(s.time_zone) }) : zone(s.time_zone) }}</span></span>
          } @empty {
            <app-add>{{ t('setup.hours_add', 'Hours') }}</app-add>
          }
        } @else {
          <span class="skel" style="width:60%"></span><span class="skel" style="width:40%"></span>
        }
      </div>
    </section>
    <section class="card su-t wide-p">
      <h2><a routerLink="/setup/mail"><app-i m="mail" [s]="18" />{{ t('setup.page.mail', 'Support mail') }}</a></h2>
      <div class="su-p">
        @if (mail(); as m) {
          <app-link [state]="m.link" [long]="true" />
          <p class="su-n"><span>{{ m.head }}</span>@if (held(); as n) {<span>{{ t('setup.mail_held', '{n, plural, one {# message held for you to look at} other {# messages held for you to look at}}', { n }) }}</span>}</p>
        } @else {
          <span class="skel" style="width:60%"></span>
        }
      </div>
    </section>
    }
  `,
})
export class SupportTiles {
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  protected readonly t = t;
  protected readonly zone = zoneLabel;
  private readonly on = () => (this.api.object('case') ? true : undefined);
  protected readonly promises = resource({ params: this.on, loader: () => this.desk.promises().catch(() => []) });
  protected readonly schedules = resource({ params: this.on, loader: () => this.desk.hours().catch(() => []) });
  private readonly boxes = resource({ params: this.on, loader: () => this.desk.mailboxes().catch(() => []) });
  protected readonly mail = computed(() => this.boxes.value() && mailStands(this.boxes.value()!));
  private readonly holds = resource({ params: this.on, loader: () => this.desk.held().catch(() => []) });
  protected readonly held = computed(() => this.holds.value()?.length ?? 0);
  private readonly longest = computed(() => Math.max(1, ...(this.promises.value() ?? []).map(p => p.resolution_minutes ?? p.first_reply_minutes ?? 0)));

  protected len(m: number | null) { return m ? Math.max(4, (m / this.longest()) * 100) : 0; }
  protected said(p: Policy) { const len = p.business_hours ? hourSpan : span; return [p.first_reply_minutes ? t('setup.tile.reply_in', 'reply in {time}', { time: len(p.first_reply_minutes) }) : '', p.resolution_minutes ? t('setup.tile.solved_in', 'solved in {time}', { time: len(p.resolution_minutes) }) : ''].filter(Boolean).join(' · '); }
}
