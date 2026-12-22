import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec } from '../api';
import { t } from '../i18n';
import { plural, since, when } from '../format';
import { Add, Face, Glyph, Late, Meaning, Tile, glyphFor } from '../marks/marks';
import { RunDot, RunMark } from '../marks/marks-setup';
import {
  About, AccessSettings, AgentSetup, AuditLine, Company, Flow, Run, Scoring, SetupApi, SetupPipeline, Spread, Storage, Stuck, Waiting, WebForm, Work,
  banded, bytes, columns, near, runDots, share, used, zoneName,
} from './api';
import { tell } from './audit';
import { Shell } from '../shell/shell';
import { Mailbox, Support } from '../../crm/support';
import { SupportTiles } from '../../setup-support';
import { SameTile } from '../same/setup';
import { Same, SameFigures } from '../same/api';
import { stepGlyph } from '../agent/line';

const six = ['lead', 'contact', 'account', 'opportunity', 'case', 'campaign'];
const week = [1, 2, 3, 4, 5, 6, 0];

/** What each tile reads; a tile draws its own shape until its part is here. */
interface Got {
  flows: Flow[]; run: Run | null; work: Work; stuck: Stuck[]; storage: Storage; access: AccessSettings; pipes: SetupPipeline[]; scoring: Scoring; spread: Spread;
  forms: WebForm[]; company: Company; audit: AuditLine[]; removed: Waiting[]; bin: Rec[]; about: About; mail: Mailbox[]; same: SameFigures; agent: AgentSetup;
}
/** What needs an Admin, in the colour contract's tone: failed is red, waiting for a person amber, not joined yet grey. */
interface Need { tone: 'bad' | 'ask' | 'off'; glyph: Meaning; what: string; detail: string; act: string; link: string[]; query?: Rec }

/**
 * Setup's home, an Admin's cockpit: first what needs them now (a flow that failed, work that
 * gave up, a field whose index could not be made, storage nearly full), each with the button
 * that goes to fix it; then every section as a tile that shows where it stands in a shape:
 * the objects as their marks, the flows on and off, each pipeline's stages by what is in
 * them, who holds each role, the room used, how the leads score, the week the company works.
 */
@Component({
  selector: 'app-setup',
  imports: [Add, Face, Glyph, Late, RouterLink, RunMark, SameTile, SupportTiles, Tile],
  template: `
    <header class="su-head"><h1>Setup</h1></header>
    @let g = got();
    @if (needs().length) {
      <ul class="attn" aria-label="Needs you">
        @for (n of needs(); track n.what) {
          <li [class]="n.tone"><app-i [m]="n.glyph" [s]="20" /><span class="attn-t"><b>{{ n.what }}</b>@if (n.detail) {<span>{{ n.detail }}</span>}</span><a class="btn" [class.primary]="$first" [routerLink]="n.link" [queryParams]="n.query">{{ n.act }}</a></li>
        }
      </ul>
    } @else if (g.flows && g.work && g.storage && (g.mail || !api.object('case'))) {
      <p class="allok"><app-i m="done" [s]="16" [b]="true" />Nothing needs you</p>
    }
    <div class="su">
      <section class="card su-t su-ag" [class.all]="agentDone() === g.agent?.steps?.length">
        <h2><a routerLink="/setup/agent"><app-i m="agent" [s]="18" />{{ t('agent.title', 'Bring your agent') }}</a></h2>
        <div class="su-p">
          @if (g.agent; as ag) {
            <span class="su-agm" aria-hidden="true">@for (s of ag.steps; track s.key) {<span [class.on]="s.done"><app-i [m]="stepGlyph[s.key]" [s]="16" /></span>}</span>
            <p class="su-n"><span>{{ t('agent.progress', '{done} of {n} set up', { done: agentDone(), n: ag.steps.length }) }}</span></p>
          } @else if (failed().includes('agent')) {
            <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
          } @else {
            <span class="su-objs" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of bones(5); track b) {<span class="skel sq24"></span>}</span>
          }
        </div>
      </section>

      <section class="card su-t wide-p">
        <h2><a routerLink="/setup/objects"><app-i m="objects" [s]="18" />Object Manager</a></h2>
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
              <a class="su-o plus" routerLink="/setup/objects" [queryParams]="{ new: 1 }" aria-label="New object" title="New object"><app-i m="add" [s]="14" [b]="true" /></a>
            </span>
            <p class="su-n">@if (pointed(); as p) {<b>{{ p }}</b>} @else {<span>{{ t('setup.tile.objects', '{n, plural, one {# object} other {# objects}}', { n: objects().length }) }}</span>@if (custom(); as n) {<span>{{ t('setup.tile.yours', '{n} yours', { n }) }}</span>}}</p>
          } @else {
            <span class="su-objs" role="status" aria-label="Loading">@for (b of bones(11); track b) {<span class="skel sq24"></span>}</span>
          }
        </div>
      </section>

      <section class="card su-t wide-p">
        <h2><a routerLink="/setup/flows"><app-i m="flow" [s]="18" />Flows</a></h2>
        <div class="su-p">
          @if (g.flows; as flows) {
            <span class="su-fls" role="img" [attr.aria-label]="on() + ' of ' + flows.length + ' flows are on'">
              @for (f of shownFlows(); track f.id) {<span class="su-fl" [class.calm]="!f.is_active" [title]="f.name + (f.is_active ? ': on' : ': off')">@if (f.object) {<app-tile [object]="f.object" size="xs" />}<span>{{ f.name }}</span>@if (f.last_run_state) {<app-run [dots]="[dot(f.last_run_state)]" [label]="f.last_run_state" />@if (f.last_run_state === 'failed') {<span class="su-flw">{{ t('setup.tile.failed', 'Failed') }}</span>}}</span>}
            </span>
            <p class="su-n"><b>{{ on() }}</b> on@if (flows.length > on()) {<span><b>{{ flows.length - on() }}</b> off</span>}@if (failedRuns(); as n) {<app-late>{{ n }} failed in the last day</app-late>}</p>
            @if (g.run; as r) {<p class="su-run"><app-run [dots]="runDots(r)" [label]="r.flow + ', ' + r.state" /><span class="meta"><span class="su-rf">{{ r.flow }}</span><span>{{ ended(r.state) }} · {{ when(r.started_at) }}</span></span></p>}
          } @else if (failed().includes('flows')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="su-objs" role="status" aria-label="Loading">@for (b of bones(6); track b) {<span class="skel sq24"></span>}</span>
          }
        </div>
      </section>

      <section class="card su-t wide-p">
        <h2><a routerLink="/setup/pipelines"><app-i m="adjust" [s]="18" />Pipelines</a></h2>
        <div class="su-p">
          @if (shapes(); as shapes) {
            <span class="su-pls">
              @for (p of shapes; track p.name + p.object) {
                <span class="su-pl">
                  <span class="su-cols" role="img" [attr.aria-label]="p.name + ': ' + p.open + ' open'">@for (c of p.cols; track $index) {<span [title]="c.name"><small>{{ c.n }}</small><i [style.height]="'calc((100% - 14px) * ' + c.h / 100 + ')'"></i></span>}</span>
                  <span class="su-n"><b>{{ p.name }}</b><span>{{ p.open }} open</span></span>
                </span>
              }
            </span>
          } @else if (failed().includes('pipes')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="su-cols bone" role="status" aria-label="Loading">@for (h of [60, 90, 40, 70, 50]; track h) {<span><i class="skel" [style.height.%]="h"></i></span>}</span>
          }
        </div>
      </section>

      @if (api.cat() && !api.cat()!.alone) {
        <section class="card su-t wide4">
          <h2><a routerLink="/setup/access"><app-i m="access" [s]="18" />Access</a></h2>
          <div class="su-p">
            @if (g.access; as a) {
              <span class="su-roles">
                @for (r of a.roles; track r.name) {
                  <span><span class="avs">@for (p of holders(a, r.name).slice(0, 5); track p.id) {<app-face [name]="p.name" />} @empty {<app-face [name]="null" />}</span><span class="su-n"><b>{{ r.title }}</b>@if (holders(a, r.name).length > 5) {<span>+{{ holders(a, r.name).length - 5 }}</span>}</span></span>
                }
              </span>
            } @else if (failed().includes('access')) {
              <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
            } @else {
              <span class="su-roles" role="status" aria-label="Loading">@for (b of bones(5); track b) {<span><span class="skel circ26"></span><span class="skel" style="width:48px"></span></span>}</span>
            }
          </div>
        </section>
      }

      <section class="card su-t">
        <h2><a routerLink="/setup/storage"><app-i m="doc" [s]="18" />Storage</a></h2>
        <div class="su-p">
          @if (g.storage; as s) {
            <p class="su-big"><b>{{ bytes(used(s)) }}</b>&ngsp;<span class="meta">@if (near(s)) {of {{ bytes(s.room_bytes) }}} @else {used}</span></p>
            @if (near(s)) {<span class="su-bar" [class.warn]="share(s) >= 80" [class.full]="share(s) >= 100" role="img" [attr.aria-label]="share(s) + '% used'"><i [style.width.%]="share(s)"></i></span>}
            @else {<span class="su-mix" role="img" [attr.aria-label]="'Records ' + bytes(s.database_bytes) + ', files ' + bytes(s.files_bytes)"><i class="s-db" [style.flex-grow]="s.database_bytes"></i><i class="s-fs" [style.flex-grow]="s.files_bytes"></i></span><span class="meta su-mixk"><span><i class="s-db"></i>Records</span><span><i class="s-fs"></i>{{ s.files }} {{ s.files === 1 ? 'file' : 'files' }}</span></span>}
          } @else if (failed().includes('storage')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="skel" style="width:40%;height:22px"></span><span class="skel" style="width:100%;height:8px"></span>
          }
        </div>
      </section>

      <section class="card su-t">
        <h2><a routerLink="/setup/scoring"><app-i m="chart-bars" [s]="18" />Lead scoring</a></h2>
        <div class="su-p">
          @if (g.scoring && g.spread) {
            @if (rulesOn()) {
              <span class="su-sc"><span class="su-hist" role="img" [attr.aria-label]="bands().hot + ' hot, ' + bands().warm + ' warm, ' + bands().cold + ' cold'">@for (c of hist(); track $index) {<i [class]="c.band" [style.height.%]="c.h"></i>}</span>
                <span class="su-ax" aria-hidden="true">@for (t of marks(); track t[0]) {<small [style.left.%]="t[1]">{{ t[0] }}</small>}</span></span>
              <p class="su-n"><span><b>{{ bands().hot }}</b> hot</span><span><b>{{ bands().warm }}</b> warm</span><span><b>{{ bands().cold }}</b> cold</span></p>
            } @else {
              <app-add>Rules</app-add>
            }
          } @else if (failed().includes('scoring') || failed().includes('spread')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="su-hist bone" role="status" aria-label="Loading">@for (h of [30, 80, 100, 60, 40, 20, 10]; track h) {<i class="skel" [style.height.%]="h"></i>}</span>
          }
        </div>
      </section>

      <section class="card su-t">
        <h2><a routerLink="/setup/forms"><app-i m="web" [s]="18" />Forms</a></h2>
        <div class="su-p">
          @if (g.forms; as forms) {
            @for (f of forms.slice(0, 3); track f.id) {<span class="rchip" [class.calm]="!f.is_active"><app-tile [object]="f.object" size="xs" /><span>{{ f.name }}</span></span>} @empty {<app-add>Form</app-add>}
            @if (forms.length) {<p class="su-n"><b>{{ formsOn() }}</b> on your site</p>}
          } @else if (failed().includes('forms')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="skel" style="width:60%"></span>
          }
        </div>
      </section>

      @defer (on idle) {<app-setup-same-tile />}

      <section class="card su-t">
        <h2><a routerLink="/setup/company"><app-i m="company" [s]="18" />Company</a></h2>
        <div class="su-p su-co">
          @if (g.company; as c) {
            <span class="su-wk" role="img" [attr.aria-label]="'Open ' + c.hours.length + ' days a week'">@for (d of week; track d) {<span>@if (day(c, d); as h) {<i [style.top.%]="h.from_minute / 14.4" [style.height.%]="(h.to_minute - h.from_minute) / 14.4"></i>}<small>{{ 'SMTWTFS'[d] }}</small></span>}</span>
            <span class="su-n"><b>{{ c.name || 'No name yet' }}</b><span>{{ c.currency }} · {{ zoneName(c.time_zone) }}</span></span>
          } @else if (failed().includes('company')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="su-wk bone" role="status" aria-label="Loading">@for (b of bones(7); track b) {<span></span>}</span>
          }
        </div>
      </section>

      @if (api.object('case')) {
        @defer (on idle) {<app-setup-support-tiles />}
      }

      <section class="card su-t wide4">
        <h2><a routerLink="/setup/audit"><app-i m="history" [s]="18" />Audit trail</a><span class="grow"></span><a class="btn quiet sm" routerLink="/setup/erase" title="For a privacy request"><app-i m="hidden" [s]="16" />Erase a person</a></h2>
        <div class="su-p">
          @if (g.audit; as lines) {
            <ul class="su-au">
              @for (l of lines.slice(0, 3); track l.id) {
                @let t = tell(l, api);
                <li><app-face [name]="l['user_id.name']" size="sm" /><span class="su-au-t">{{ l['user_id.name'] ?? '' }} {{ t.verb }} <b>{{ t.thing }}</b>@if (t.where) {<span class="meta"> {{ t.where }}</span>}</span><time class="meta">{{ when(l.changed_at) }}</time></li>
              } @empty {
                <li class="meta">No changes yet</li>
              }
            </ul>
          } @else if (failed().includes('audit')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <ul class="su-au" role="status" aria-label="Loading">@for (b of bones(3); track b) {<li><span class="skel circ22"></span><span class="skel" [style.width.%]="40 + b * 8"></span></li>}</ul>
          }
        </div>
      </section>

      <section class="card su-t">
        <h2><a routerLink="/setup/bin"><app-i m="bin" [s]="18" />Recycle Bin</a></h2>
        <div class="su-p">
          @if (g.removed && g.bin) {
            @if (g.removed.length + g.bin.length) {
              <p class="su-big"><b>{{ g.bin.length >= 50 ? '50+' : g.removed.length + g.bin.length }}</b>&ngsp;<span class="meta">to restore</span></p>
              <p class="su-n">@if (g.bin.length) {<span>{{ g.bin.length >= 50 ? '50+ records' : plural(g.bin.length, 'record') }}</span>}@if (g.removed.length) {<span>{{ plural(g.removed.length, 'field or object', 'fields and objects') }}</span>}</p>
            } @else {
              <p class="su-n"><app-i m="done" [s]="14" [b]="true" />Nothing waits</p>
            }
          } @else if (failed().includes('removed') || failed().includes('bin')) {
            <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
          } @else {
            <span class="skel" style="width:30%;height:22px"></span>
          }
        </div>
      </section>
    </div>
    <p class="su-foot"><a routerLink="/setup/about"><span class="mark"><app-i m="crm" /></span>llocal CRM@if (g.about?.version; as v) {<span class="meta">{{ v }}</span>}@if (g.about?.built_at; as at) {<span class="meta">built {{ since(at) }}</span>}</a></p>
  `,
})
export class Setup {
  protected readonly api = inject(Api);
  /** Duplicates is a page of an app's, which leaving Setup opens: its button names that app. */
  private readonly shell = inject(Shell);
  private readonly setup = inject(SetupApi);
  private readonly desk = inject(Support);
  private readonly same = inject(Same);
  protected readonly six = six;
  /** The object under the pointer or in focus: its name stands where the count was, so no mark waits on a tooltip. */
  protected readonly pointed = signal('');
  protected readonly week = week;
  protected readonly glyphFor = glyphFor;
  protected readonly stepGlyph = stepGlyph;
  protected readonly agentDone = computed(() => (this.got().agent?.steps ?? []).filter(s => s.done).length);
  protected readonly bytes = bytes;
  protected readonly used = used;
  protected readonly share = share;
  protected readonly near = near;
  protected readonly when = when;
  protected readonly since = since;
  protected readonly plural = plural;
  protected readonly runDots = runDots;
  protected readonly tell = tell;
  protected readonly zoneName = zoneName;
  protected readonly max = Math.max;
  protected bones(n: number) { return Array.from({ length: n }, (_, i) => i); }

  protected readonly got = signal<Partial<Got>>({});
  protected readonly failed = signal<string[]>([]);

  protected readonly objects = computed(() => {
    const all = (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' || o.kind === 'detail');
    return [...all.filter(o => six.includes(o.name)).sort((a, b) => six.indexOf(a.name) - six.indexOf(b.name)), ...all.filter(o => !six.includes(o.name))];
  });
  protected readonly custom = computed(() => this.objects().filter(o => o.is_custom).length);
  protected readonly core = computed(() => this.objects().filter(o => six.includes(o.name)));
  protected readonly others = computed(() => this.objects().filter(o => !six.includes(o.name)));
  protected readonly t = t;
  /** How a run ended, in a word. */
  protected ended(state: string) {
    return ({ done: t('setup.run.done', 'Done'), failed: t('setup.run.failed', 'Failed'), waiting: t('setup.run.waiting', 'Waiting') } as Record<string, string>)[state] ?? t('setup.run.running', 'Running');
  }
  protected readonly on = computed(() => (this.got().flows ?? []).filter(f => f.is_active).length);
  protected readonly failedRuns = computed(() => (this.got().flows ?? []).reduce((n, f) => n + f.failed_last_day, 0));
  protected readonly rulesOn = computed(() => (this.got().scoring?.rules ?? []).filter(r => r.is_active).length);
  protected readonly formsOn = computed(() => (this.got().forms ?? []).filter(f => f.is_active).length);
  protected readonly bands = computed(() => banded(this.got().spread!, this.got().scoring!.warm, this.got().scoring!.hot));
  /** The leads by score, ten points a column, each in its band's colour. */
  protected readonly hist = computed(() => {
    const { warm, hot } = this.got().scoring!, cols = columns(this.got().spread!, 10, Math.max(100, hot + 20)), most = Math.max(1, ...cols);
    return cols.map((n, i) => ({ h: n ? Math.max(6, (n / most) * 100) : 2, band: i * 10 >= hot ? 'hot' : i * 10 >= warm ? 'warm' : 'cold' }));
  });
  /** The flows the tile names: the one its last-run line names first, then those on, three at most. */
  protected readonly shownFlows = computed(() => {
    const last = this.got().run?.flow;
    return [...(this.got().flows ?? [])].sort((a, b) => +(b.name === last) - +(a.name === last) || +b.is_active - +a.is_active).slice(0, 3);
  });
  protected dot(state: string): RunDot { return state === 'done' ? 'ok' : state === 'failed' ? 'bad' : 'now'; }
  /** Where Warm and Hot begin, under the columns. */
  protected readonly marks = computed(() => {
    const { warm, hot } = this.got().scoring!, n = this.hist().length * 10;
    return [[warm, (warm / n) * 100], [hot, (hot / n) * 100]] as [number, number][];
  });
  /** Each pipeline as its own shape: a column an open stage, as tall as what is in it now, every column on one scale since they stand on one line. */
  protected readonly shapes = computed(() => {
    const pipes = this.got().pipes?.filter(p => p.is_active).map(p => ({ p, open: p.stages.filter(s => s.is_active && !['won', 'lost', 'closed', 'solved'].includes(s.category)) }));
    const most = Math.max(1, ...(pipes ?? []).flatMap(x => x.open.map(s => s.open ?? 0)));
    return pipes?.map(({ p, open }) => ({ name: p.name, object: p.object, cols: open.map(s => ({ name: s.name, n: s.open ?? 0, h: Math.max(3, ((s.open ?? 0) / most) * 100) })), open: open.reduce((n, s) => n + (s.open ?? 0), 0) }));
  });

  /** What needs an Admin now, the worst first; the first has the filled button. */
  protected readonly needs = computed<Need[]>(() => {
    const g = this.got(), out: Need[] = [];
    for (const f of g.flows ?? []) {
      if (!f.failed_last_day) continue;
      // The server says "Step 2 needs …" when the flow, not the record, is what must change.
      const step = /^Step (\d+) needs /.exec(f.last_run_error ?? '')?.[1];
      out.push({ tone: 'bad', glyph: 'failed', what: `${f.name} failed ${f.failed_last_day === 1 ? 'a run' : f.failed_last_day + ' runs'} in the last day`, detail: f.last_run_error ?? '',
        act: step ? `Fix step ${step}` : 'See why', link: ['/setup', 'flows', String(f.id)], query: step ? { step: +step - 1 } : { tab: 'runs' } });
    }
    if (g.stuck?.length) out.push({ tone: 'bad', glyph: 'failed', what: `${g.stuck[0].what} gave up${g.stuck.length > 1 ? `, and ${g.stuck.length - 1} more` : ''}`, detail: g.stuck[0].error, act: 'Open Work', link: ['/setup', 'flows', 'work'] });
    for (const o of this.api.cat()?.objects ?? []) {
      for (const f of o.fields as (typeof o.fields[number] & { broken?: string })[]) {
        if (f.problem || f.broken) out.push({ tone: 'bad', glyph: 'failed', what: `${f.label} on ${o.plural_label} needs fixing`, detail: f.problem ?? f.broken!, act: 'Open the field', link: ['/setup', 'objects', o.name], query: { field: f.name } });
      }
      const rule = (o as { rules?: { name: string; broken?: string }[] }).rules?.find(r => r.broken);
      if (rule) out.push({ tone: 'bad', glyph: 'failed', what: `The rule ${rule.name} stopped working`, detail: rule.broken!, act: 'Open the rule', link: ['/setup', 'objects', o.name], query: { tab: 'rules' } });
    }
    // Cases come in and no real mailbox answers them: replies stay inside the CRM.
    const cases = g.pipes?.filter(p => p.object === 'case').flatMap(p => p.stages).filter(s => !['closed', 'solved'].includes(s.category)).reduce((n, s) => n + (s.open ?? 0), 0);
    if (cases && g.mail && !g.mail.some(m => m.system !== 'standin' && m.is_active)) out.push({ tone: 'off', glyph: 'mail', what: 'Support has no real mailbox', detail: 'Replies stay inside this CRM: customers read them on their page.', act: 'Connect a mailbox', link: ['/connections'] });
    if (g.same?.waiting) out.push({ tone: 'ask', glyph: 'ask', what: t('setup.same_waits', '{n, plural, one {A possible duplicate waits} other {# possible duplicates wait}}', { n: g.same.waiting }), detail: '', act: t('setup.same_open_in', 'Open Duplicates in {app}', { app: this.shell.nameOf(this.shell.apps().find(a => a === this.api.me()?.home_app) ?? this.shell.apps()[0] ?? '') }), link: ['/duplicates'] });
    if (g.storage && share(g.storage) >= 90) out.push({ tone: 'bad', glyph: 'failed', what: 'Storage is nearly full', detail: `${bytes(used(g.storage))} of ${bytes(g.storage.room_bytes)}`, act: 'See what takes room', link: ['/setup', 'storage'] });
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

  /** Reads each section's state; what failed says so on its tile, with Try again. */
  protected load() {
    const s = this.setup;
    this.failed.set([]);
    this.read('flows', s.flows()).then(flows => {
      const last = (flows ?? []).filter(f => f.last_run_at).sort((a, b) => b.last_run_at!.localeCompare(a.last_run_at!))[0];
      if (last) this.read('run', s.runs(last.id, 1).then(r => r[0] ?? null));
    });
    this.read('work', s.work()).then(w => { if (w?.gave_up) this.read('stuck', s.gaveUp()); });
    this.read('storage', s.storage());
    this.read('same', this.same.figures());
    this.read('access', s.access());
    this.read('pipes', Promise.all([...new Set(this.api.cat()!.pipelines.map(p => p.object))].map(o => s.pipelines(o))).then(all => all.flat()));
    this.read('scoring', s.scoring()).then(sc => { if (sc) this.read('spread', s.spread(sc.rules)); });
    this.read('forms', s.forms());
    this.read('company', s.company());
    this.read('audit', s.audit());
    this.read('removed', s.removed());
    this.read('bin', this.api.bin());
    this.read('about', s.about());
    this.read('agent', s.agent());
    if (this.api.object('case')) this.read('mail', this.desk.mailboxes());
  }

  /** Who holds a role, each under the first of theirs: an Admin who also holds Sales is an Admin. */
  protected holders(a: AccessSettings, role: string) { return a.people.filter(p => !p.gone_at && a.roles.find(r => p.roles.includes(r.name))?.name === role); }
  protected day(c: Company, weekday: number) { return c.hours.find(h => h.weekday === weekday); }
}

/** An address that leads nowhere says so, with the way back. */
@Component({
  selector: 'app-lost',
  imports: [RouterLink],
  template: `<div class="state"><h2>There’s nothing at this address</h2><p>It may have moved. Search finds any record or page.</p><a class="btn" routerLink="/">Go home</a></div>`,
})
export class Lost {}
