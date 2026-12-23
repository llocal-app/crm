import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { NgComponentOutlet } from '@angular/common';
import { RouterLink } from '@angular/router';
import { Api, Rec } from '../api';
import { bold, parts, t } from '../i18n';
import { since, weekdayLetter, when, zoneLabel } from '../format';
import { Face, Glyph, Late, Phrase, Tile, glyphFor } from '../marks/marks';
import { RunDot, RunMark } from '../marks/marks-setup';
import {
  About, AccessSettings, AgentSetup, AuditLine, Company, Flow, Run, SetupApi, SetupPipeline, Storage, Stuck, Waiting, Work,
  bytes, near, runDots, runEnded, share, used,
} from './api';
import { RecordApi } from '../record/api';
import { tell } from './tell';
import { Shell } from '../shell/shell';
import { SameTile } from '../same/setup';
import { Same, SameFigures } from '../same/api';
import { own as agents } from '../agent/line';
import { app } from '../manifest';
import { partOf } from '../parts';
import { Need, own } from './kind';

const week = [1, 2, 3, 4, 5, 6, 0];

interface Got {
  flows: Flow[]; run: Run | null; work: Work; stuck: Stuck[]; storage: Storage; access: AccessSettings; pipes: SetupPipeline[];
  company: Company; audit: AuditLine[]; removed: Waiting[]; bin: Rec[]; about: About; same: SameFigures; agent: AgentSetup;
}

@Component({
  selector: 'app-setup',
  imports: [Face, Glyph, Late, NgComponentOutlet, Phrase, RouterLink, RunMark, SameTile, Tile],
  template: `
    <header class="su-head"><h1>{{ t('setup.title', 'Setup') }}</h1></header>
    @let g = got();
    @if (needs().length) {
      <ul class="attn" [attr.aria-label]="t('setup.needs_you', 'Needs you')">
        @for (n of needs(); track n.what) {
          <li [class]="n.tone"><app-i [m]="n.glyph" [s]="20" /><span class="attn-t"><b>{{ n.what }}</b>@if (n.detail) {<span>{{ n.detail }}</span>}</span><a class="btn" [class.primary]="$first" [routerLink]="n.link" [queryParams]="n.query">{{ n.act }}</a></li>
        }
      </ul>
    } @else if (g.flows && g.work && g.storage && asked()) {
      <p class="allok"><app-i m="done" [s]="16" [b]="true" />{{ t('setup.needs_nothing', 'Nothing needs you') }}</p>
    }
    <div class="su">
      @for (name of own.home; track name) {@switch (name) {
      @case ('agent') {
      <section [class.small]="own.small?.includes(name)" class="card su-t su-ag" [class.all]="agentDone() === g.agent?.steps?.length">
        <h2><a routerLink="/setup/agent"><app-i m="agent" [s]="18" />{{ t('agent.title', 'Bring your agent') }}</a></h2>
        <div class="su-p">
          @if (g.agent; as ag) {
            <span class="su-agm" aria-hidden="true">@for (s of ag.steps; track s.key) {<span [class.on]="s.done"><app-i [m]="stepGlyph(s.key)" [s]="16" /></span>}</span>
            <p class="su-n"><span>{{ t('agent.progress', '{done} of {n} set up', { done: agentDone(), n: ag.steps.length }) }}</span></p>
          } @else if (failed().includes('agent')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="su-objs" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(5); track b) {<span class="skel sq24"></span>}</span>
          }
        </div>
      </section>
      }
      @case ('objects') {
      <section [class.small]="own.small?.includes(name)" class="card su-t wide-p">
        <h2><a routerLink="/setup/objects"><app-i m="objects" [s]="18" />{{ t('setup.page.objects', 'Object Manager') }}</a></h2>
        <div class="su-p">
          @if (api.cat()) {
            <span class="su-six" role="group" [attr.aria-label]="t('setup.tile.core', 'Core objects')">
              @for (o of core(); track o.name) {<a class="su-om named" [routerLink]="['/setup', 'objects', o.name]"><app-tile [object]="o.name" size="sm" /><small>{{ o.plural_label }}</small></a>}
            </span>
            <span class="su-objs" role="group" [attr.aria-label]="t('setup.tile.others', 'The other objects')">
              @for (o of others(); track o.name) {
                <a class="su-om" [routerLink]="['/setup', 'objects', o.name]" [title]="o.label" [attr.aria-label]="o.label" (pointerenter)="pointed.set(o.label)" (pointerleave)="pointed.set('')" (focus)="pointed.set(o.label)" (blur)="pointed.set('')">
                  <span class="su-o" [class.cu]="o.is_custom"><app-i [m]="glyphFor(o.name)" [s]="14" /></span>
                </a>
              }
              <a class="su-o plus" routerLink="/setup/objects" [queryParams]="{ new: 1 }" [attr.aria-label]="t('setup.object.new', 'New object')" [title]="t('setup.object.new', 'New object')"><app-i m="add" [s]="14" [b]="true" /></a>
            </span>
            <p class="su-n">@if (pointed(); as p) {<b>{{ p }}</b>} @else {<span>{{ t('setup.tile.objects', '{n, plural, one {# object} other {# objects}}', { n: objects().length }) }}</span>@if (custom(); as n) {<span>{{ t('setup.tile.yours', '{n} yours', { n }) }}</span>}}</p>
          } @else {
            <span class="su-objs" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(11); track b) {<span class="skel sq24"></span>}</span>
          }
        </div>
      </section>
      }
      @case ('flows') {
      <section [class.small]="own.small?.includes(name)" class="card su-t wide-p">
        <h2><a routerLink="/setup/flows"><app-i m="flow" [s]="18" />{{ own.words['flows']?.() ?? t('setup.page.flows', 'Flows') }}</a></h2>
        <div class="su-p">
          @if (g.flows; as flows) {
            <span class="su-fls" role="img" [attr.aria-label]="t('setup.tile.flows_on', '{n} of {all} flows are on', { n: on(), all: flows.length })">
              @for (f of shownFlows(); track f.id) {<span class="su-fl" [class.calm]="!f.is_active" [title]="t('setup.tile.flow_on', '{name}: {on, select, yes {on} other {off}}', { name: f.name, on: f.is_active ? 'yes' : 'no' })">@if (f.object) {<app-tile [object]="f.object" size="xs" />}<span>{{ f.name }}</span>@if (f.last_run_state) {<app-run [dots]="[dot(f.last_run_state)]" [label]="ended(f.last_run_state)[0]" />@if (f.last_run_state === 'failed') {<span class="su-flw">{{ t('setup.tile.failed', 'Failed') }}</span>}}</span>}
            </span>
            <p class="su-n"><app-phrase [of]="parts('setup.tile.on', '{n} on', { n: bold(on()) })" />@if (flows.length > on()) {<span><app-phrase [of]="parts('setup.tile.off', '{n} off', { n: bold(flows.length - on()) })" /></span>}@if (failedRuns(); as n) {<app-late>{{ t('setup.tile.failed_day', '{n} failed in the last day', { n }) }}</app-late>}</p>
            @if (g.run; as r) {<p class="su-run"><app-run [dots]="runDots(r)" [label]="r.flow + ', ' + ended(r.outcome || r.state)[0]" /><span class="meta"><span class="su-rf">{{ r.flow }}</span><span>{{ ended(r.outcome || r.state)[0] }} · {{ when(r.started_at) }}</span></span></p>}
          } @else if (failed().includes('flows')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="su-objs" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(6); track b) {<span class="skel sq24"></span>}</span>
          }
        </div>
      </section>
      }
      @case ('pipelines') {
      <section [class.small]="own.small?.includes(name)" class="card su-t wide-p">
        <h2><a routerLink="/setup/pipelines"><app-i m="adjust" [s]="18" />{{ own.words['pipelines']?.() ?? t('setup.page.pipelines', 'Pipelines') }}</a></h2>
        <div class="su-p">
          @if (shapes(); as shapes) {
            <span class="su-pls">
              @for (p of shapes; track p.name + p.object) {
                <span class="su-pl">
                  <span class="su-cols" [class.many]="p.cols.length > 12" role="img" [attr.aria-label]="p.name + ': ' + p.open + ' open'">@for (c of p.cols; track $index) {<span [title]="c.name"><small>{{ c.n }}</small><i [style.height]="'calc((100% - 14px) * ' + c.h / 100 + ')'"></i></span>}</span>
                  <span class="su-n"><b>{{ p.name }}</b><span>{{ t('setup.tile.open', '{n} open', { n: p.open }) }}</span></span>
                </span>
              }
            </span>
          } @else if (failed().includes('pipes')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="su-cols bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (h of [60, 90, 40, 70, 50]; track h) {<span><i class="skel" [style.height.%]="h"></i></span>}</span>
          }
        </div>
      </section>
      }
      @case ('access') {
      @if (api.cat() && !api.cat()!.alone) {
        <section [class.small]="own.small?.includes(name)" class="card su-t wide4">
          <h2><a routerLink="/setup/access"><app-i m="access" [s]="18" />{{ t('setup.page.access', 'Access') }}</a></h2>
          <div class="su-p">
            @if (g.access; as a) {
              <span class="su-roles">
                @for (r of a.roles; track r.name) {
                  <span><span class="avs">@for (p of holders(a, r.name).slice(0, 5); track p.id) {<app-face [name]="p.name" />} @empty {<app-face [name]="null" />}</span><span class="su-n"><b>{{ r.title }}</b>@if (holders(a, r.name).length > 5) {<span>+{{ holders(a, r.name).length - 5 }}</span>}</span></span>
                }
              </span>
            } @else if (failed().includes('access')) {
              <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
            } @else {
              <span class="su-roles" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(5); track b) {<span><span class="skel circ26"></span><span class="skel" style="width:48px"></span></span>}</span>
            }
          </div>
        </section>
      }
      }
      @case ('storage') {
      <section [class.small]="own.small?.includes(name)" class="card su-t">
        <h2><a routerLink="/setup/storage"><app-i m="doc" [s]="18" />{{ t('setup.page.storage', 'Storage') }}</a></h2>
        <div class="su-p">
          @if (g.storage; as s) {
            <p class="su-big"><b>{{ bytes(used(s)) }}</b>&ngsp;<span class="meta">{{ near(s) ? t('storage.of_room', 'of {room}', { room: bytes(s.room_bytes) }) : t('storage.used', 'used') }}</span></p>
            @if (near(s)) {<span class="su-bar" [class.warn]="share(s) >= 80" [class.full]="share(s) >= 100" role="img" [attr.aria-label]="share(s) + '% used'"><i [style.width.%]="share(s)"></i></span>}
            @else {<span class="su-mix" role="img" [attr.aria-label]="t('setup.tile.room', 'Records {records}, files {files}', { records: bytes(s.database_bytes), files: bytes(s.files_bytes) })"><i class="s-db" [style.flex-grow]="s.database_bytes"></i><i class="s-fs" [style.flex-grow]="s.files_bytes"></i></span><span class="meta su-mixk"><span><i class="s-db"></i>{{ t('launcher.records', 'Records') }}</span><span><i class="s-fs"></i>{{ t('setup.tile.files', '{n, plural, one {# file} other {# files}}', { n: s.files }) }}</span></span>}
          } @else if (failed().includes('storage')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="skel" style="width:40%;height:22px"></span><span class="skel" style="width:100%;height:8px"></span>
          }
        </div>
      </section>
      }
      @case ('same') {
      @defer (on idle) {<app-setup-same-tile />}
      }
      @case ('company') {
      <section [class.small]="own.small?.includes(name)" class="card su-t">
        <h2><a routerLink="/setup/company"><app-i m="company" [s]="18" />{{ t('setup.page.company', 'Company') }}</a></h2>
        <div class="su-p su-co">
          @if (g.company; as c) {
            <span class="su-wk" role="img" [attr.aria-label]="t('setup.tile.days', 'Open {n} days a week', { n: c.hours.length })">@for (d of week; track d) {<span>@if (day(c, d); as h) {<i [style.top.%]="h.from_minute / 14.4" [style.height.%]="(h.to_minute - h.from_minute) / 14.4"></i>}<small>{{ weekdayLetter(d) }}</small></span>}</span>
            <span class="su-n"><b>{{ c.name || t('company.no_name', 'No name yet') }}</b><span>{{ c.currency }} · {{ zoneLabel(c.time_zone) }}</span></span>
          } @else if (failed().includes('company')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="su-wk bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(7); track b) {<span></span>}</span>
          }
        </div>
      </section>
      }
      @case ('audit') {
      <section [class.small]="own.small?.includes(name)" class="card su-t wide4">
        <h2><a routerLink="/setup/audit"><app-i m="history" [s]="18" />{{ t('setup.page.audit', 'Audit trail') }}</a><span class="grow"></span>@if (own.erase; as e) {<a class="btn quiet sm" [routerLink]="e.link" [title]="e.why()"><app-i m="hidden" [s]="16" />{{ e.label() }}</a>}</h2>
        <div class="su-p">
          @if (g.audit; as lines) {
            <ul class="su-au">
              @for (l of lines.slice(0, 3); track l.id) {
                @let t = tell(l, api);
                <li><app-face [name]="l['user_id.name']" size="sm" /><span class="su-au-t">{{ l['user_id.name'] ?? '' }} {{ t.verb }} <b>{{ t.thing }}</b>@if (t.where) {<span class="meta"> {{ t.where }}</span>}</span><time class="meta">{{ when(l.changed_at) }}</time></li>
              } @empty {
                <li class="meta">{{ t('setup.tile.no_changes', 'No changes yet') }}</li>
              }
            </ul>
          } @else if (failed().includes('audit')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <ul class="su-au" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(3); track b) {<li><span class="skel circ22"></span><span class="skel" [style.width.%]="40 + b * 8"></span></li>}</ul>
          }
        </div>
      </section>
      }
      @case ('bin') {
      <section [class.small]="own.small?.includes(name)" class="card su-t">
        <h2><a routerLink="/setup/bin"><app-i m="bin" [s]="18" />{{ t('route.bin', 'Recycle Bin') }}</a></h2>
        <div class="su-p">
          @if (g.removed && g.bin) {
            @if (g.removed.length + g.bin.length) {
              <p class="su-big"><b>{{ g.bin.length >= 50 ? '50+' : g.removed.length + g.bin.length }}</b>&ngsp;<span class="meta">{{ t('setup.tile.to_restore', 'to restore') }}</span></p>
              <p class="su-n">@if (g.bin.length) {<span>{{ g.bin.length >= 50 ? t('setup.tile.bin_many', '50+ records') : t('setup.tile.bin_records', '{n, plural, one {# record} other {# records}}', { n: g.bin.length }) }}</span>}@if (g.removed.length) {<span>{{ t('setup.tile.bin_fields', '{n, plural, one {# field or object} other {# fields and objects}}', { n: g.removed.length }) }}</span>}</p>
            } @else {
              <p class="su-n"><app-i m="done" [s]="14" [b]="true" />{{ t('setup.tile.none_wait', 'Nothing waits') }}</p>
            }
          } @else if (failed().includes('removed') || failed().includes('bin')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="skel" style="width:30%;height:22px"></span>
          }
        </div>
      </section>
      }
      @default {<ng-container *ngComponentOutlet="own.tiles[name]" />}
      }}
    </div>
    <p class="su-foot"><a routerLink="/setup/about"><span class="mark"><app-i [m]="app.mark" /></span>{{ app.name }}@if (g.about?.version; as v) {<span class="meta">{{ v }}</span>}@if (g.about?.built_at; as at) {<span class="meta">{{ t('about.built', 'built {when}', { when: since(at) }) }}</span>}</a></p>
  `,
})
export class Setup {
  protected readonly api = inject(Api);
  private readonly shell = inject(Shell);
  private readonly setup = inject(SetupApi);
  private readonly records = inject(RecordApi);
  private readonly same = inject(Same);
  protected readonly own = own();
  protected readonly app = app;
  protected readonly pointed = signal('');
  protected readonly week = week;
  protected readonly glyphFor = glyphFor;
  protected stepGlyph(key: string) { return agents().steps[key]?.glyph ?? 'people'; }
  protected readonly agentDone = computed(() => (this.got().agent?.steps ?? []).filter(s => s.done).length);
  protected readonly bytes = bytes;
  protected readonly used = used;
  protected readonly share = share;
  protected readonly near = near;
  protected readonly when = when;
  protected readonly since = since;
  protected readonly runDots = runDots;
  protected readonly tell = tell;
  protected readonly zoneLabel = zoneLabel;
  protected readonly weekdayLetter = weekdayLetter;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected bones(n: number) { return Array.from({ length: n }, (_, i) => i); }

  protected readonly got = signal<Partial<Got>>({});
  protected readonly failed = signal<string[]>([]);

  protected readonly objects = computed(() => {
    const all = (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' || o.kind === 'detail');
    return [...all.filter(o => this.own.core.includes(o.name)).sort((a, b) => this.own.core.indexOf(a.name) - this.own.core.indexOf(b.name)), ...all.filter(o => !this.own.core.includes(o.name))];
  });
  protected readonly custom = computed(() => this.objects().filter(o => o.is_custom).length);
  protected readonly core = computed(() => this.objects().filter(o => this.own.core.includes(o.name)));
  protected readonly others = computed(() => this.objects().filter(o => !this.own.core.includes(o.name)));
  protected readonly t = t;
  protected readonly ended = runEnded;
  protected readonly on = computed(() => (this.got().flows ?? []).filter(f => f.is_active).length);
  protected readonly failedRuns = computed(() => (this.got().flows ?? []).reduce((n, f) => n + f.failed_last_day, 0));
  protected readonly shownFlows = computed(() => {
    const last = this.got().run?.flow;
    return [...(this.got().flows ?? [])].sort((a, b) => +(b.name === last) - +(a.name === last) || +b.is_active - +a.is_active).slice(0, 3);
  });
  protected dot(how: string): RunDot { return runEnded(how)[1] ? 'bad' : how === 'done' ? 'ok' : how === 'waiting' || how === 'running' ? 'now' : 'skip'; }
  protected readonly shapes = computed(() => {
    const pipes = this.got().pipes?.filter(p => p.is_active).map(p => ({ p, open: p.stages.filter(s => s.is_active && !partOf('stages', p.object)!.ends.includes(s.category)) }));
    const most = Math.max(1, ...(pipes ?? []).flatMap(x => x.open.map(s => s.open ?? 0)));
    return pipes?.map(({ p, open }) => ({ name: p.name, object: p.object, cols: open.map(s => ({ name: s.name, n: s.open ?? 0, h: Math.max(3, ((s.open ?? 0) / most) * 100) })), open: open.reduce((n, s) => n + (s.open ?? 0), 0) }));
  });

  protected readonly asked = this.own.needs?.(computed(() => this.got().pipes)) ?? signal<Need[]>([]);
  protected readonly needs = computed<Need[]>(() => {
    const g = this.got(), out: Need[] = [];
    for (const f of g.flows ?? []) {
      if (!f.failed_last_day) continue;
      const step = /^Step (\d+) needs /.exec(f.last_run_error ?? '')?.[1];
      out.push({ tone: 'bad', glyph: 'failed', what: t('setup.need_failed', '{name} failed {n, plural, one {a run} other {# runs}} in the last day', { name: f.name, n: f.failed_last_day }), detail: f.last_run_error ?? '',
        act: step ? t('setup.need_fix_step', 'Fix step {step}', { step }) : t('setup.need_why', 'See why'), link: ['/setup', 'flows', String(f.id)], query: step ? { step: +step - 1 } : { tab: 'runs' } });
    }
    if (g.stuck?.length) out.push({ tone: 'bad', glyph: 'failed', what: t('setup.need_stuck', '{what} gave up{more, plural, =0 {} other {, and # more}}', { what: g.stuck[0].what, more: g.stuck.length - 1 }), detail: g.stuck[0].error, act: t('setup.need_work', 'Open Work'), link: ['/setup', 'flows', 'work'] });
    for (const o of this.api.cat()?.objects ?? []) {
      for (const f of o.fields as (typeof o.fields[number] & { broken?: string })[]) {
        if (f.problem || f.broken) out.push({ tone: 'bad', glyph: 'failed', what: t('setup.need_field', '{field} on {objects} needs fixing', { field: f.label, objects: o.plural_label }), detail: f.problem ?? f.broken!, act: t('setup.need_open_field', 'Open the field'), link: ['/setup', 'objects', o.name], query: { field: f.name } });
      }
      const rule = (o as { rules?: { name: string; broken?: string }[] }).rules?.find(r => r.broken);
      if (rule) out.push({ tone: 'bad', glyph: 'failed', what: t('setup.need_rule', 'The rule {name} stopped working', { name: rule.name }), detail: rule.broken!, act: t('setup.need_open_rule', 'Open the rule'), link: ['/setup', 'objects', o.name], query: { tab: 'rules' } });
    }
    out.push(...(this.asked() ?? []));
    if (g.same?.waiting) out.push({ tone: 'ask', glyph: 'ask', what: t('setup.same_waits', '{n, plural, one {A possible duplicate waits} other {# possible duplicates wait}}', { n: g.same.waiting }), detail: '', act: t('setup.same_open_in', 'Open Duplicates in {app}', { app: this.shell.nameOf(this.shell.apps().find(a => a === this.api.me()?.home_app) ?? this.shell.apps()[0] ?? '') }), link: ['/duplicates'] });
    if (g.storage && share(g.storage) >= 90) out.push({ tone: 'bad', glyph: 'failed', what: t('setup.need_storage', 'Storage is nearly full'), detail: t('storage.used_out_of', '{used} of {room}', { used: bytes(used(g.storage)), room: bytes(g.storage.room_bytes) }), act: t('setup.need_storage_act', 'See what takes room'), link: ['/setup', 'storage'] });
    return out;
  });

  constructor() {
    effect(() => {
      if (this.api.cat()) untracked(() => this.load());
    });
  }

  private read<K extends keyof Got>(key: K, asked: Promise<Got[K]>) {
    return asked.then(v => (this.got.update(g => ({ ...g, [key]: v })), v), () => (this.failed.update(f => [...f, key]), undefined));
  }

  protected load() {
    const s = this.setup;
    this.failed.set([]);
    this.read('flows', s.flows()).then(flows => {
      const last = (flows ?? []).filter(f => f.last_run_at).sort((a, b) => b.last_run_at!.localeCompare(a.last_run_at!))[0];
      if (last) this.read('run', s.runs(last.id, 1).then(r => r[0] ?? null));
    });
    this.read('work', s.work()).then(w => { if (w?.gave_up) this.read('stuck', s.gaveUp()); });
    this.read('storage', s.storage());
    if (this.own.home.includes('same')) this.read('same', this.same.figures());
    this.read('access', s.access());
    if (this.own.home.includes('pipelines')) this.read('pipes', Promise.all([...new Set(this.api.cat()!.pipelines.map(p => p.object))].map(o => s.pipelines(o))).then(all => all.flat()));
    this.read('company', s.company());
    this.read('audit', s.audit());
    this.read('removed', s.removed());
    this.read('bin', this.records.bin());
    this.read('about', s.about());
    this.read('agent', s.agent());
  }

  protected holders(a: AccessSettings, role: string) { return a.people.filter(p => !p.gone_at && a.roles.find(r => p.roles.includes(r.name))?.name === role); }
  protected day(c: Company, weekday: number) { return c.hours.find(h => h.weekday === weekday); }
}

@Component({
  selector: 'app-lost',
  imports: [RouterLink],
  template: `<div class="state"><h1>{{ t('route.nothing', 'There’s nothing at this address') }}</h1><p>{{ t('route.nothing_why', 'It may have moved. Search finds any record or page.') }}</p><a class="btn" routerLink="/">{{ t('common.go_home', 'Go home') }}</a></div>`,
})
export class Lost {
  protected readonly t = t;
}
