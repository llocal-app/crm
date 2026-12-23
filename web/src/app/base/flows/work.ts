import { Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { Api, refusal } from '../api';
import { when } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import { Glyph, Info, Late, Tile } from '../marks/marks';
import { LinkMark } from '../marks/marks-setup';
import { SetupApi, Stuck, Work } from '../setup/api';
import { FlowsNav } from './nav';

@Component({
  selector: 'app-setup-work',
  imports: [FlowsNav, Glyph, Info, Late, LinkMark, RouterLink, Tile],
  template: `
    <header class="su-head"><h1>{{ t('setup.page.work', 'Work') }}</h1><app-info text="{{ t('work.about', 'Flows, waits, clocks and sends are work that falls due. Once this app is live at llocal, its schedule calls {app} every 15 minutes and what is due is done. Until then, due work is done while someone has {app} open, or by Run now.') }}" /><span class="grow"></span>
      @if (work(); as w) {<button type="button" class="btn" [class.primary]="w.due > 0" [disabled]="running()" (click)="runNow()"><app-i m="refresh" [s]="18" />{{ running() ? t('enrich.working', 'Working') : t('work.run_now', 'Run now') }}</button>}</header>
    <app-flows-nav [gaveUp]="work()?.gave_up ?? 0" />
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('work.failed', 'Work didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!work()) {
      <div class="card wo" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel" style="width:200px;height:28px"></span><div class="wo-n">@for (r of [0, 1, 2]; track r) {<span class="skel" style="width:72px;height:36px"></span>}</div></div>
    } @else {
      @let w = work()!;
      <section class="card wo" aria-label="{{ t('work.whether', 'Whether {app} runs by itself') }}">
        <div class="wo-by">
          <span class="wo-e"><span class="wo-end"><app-i m="date" [s]="18" /></span><small>{{ t('work.schedule', 'llocal’s schedule') }}</small></span>
          <app-link [state]="w.runs_by_itself ? 'ok' : 'off'" [long]="true" />
          <span class="wo-e"><span class="mark"><app-i [m]="mark" /></span><small>{{ t('work.this', 'This app') }}</small></span>
          <span class="wo-t"><b>{{ t('work.itself', '{state, select, runs {Runs by itself} stopped {Stopped running by itself} other {Doesn’t run by itself yet}}', { state: w.runs_by_itself ? 'runs' : w.ticked_at ? 'stopped' : 'not' }) }}</b>
            <span class="meta">@if (w.ticked_at) {{{ t('work.ran', 'Last ran {when}{more, select, yes {, next about {next}} other {}}', { when: when(w.ticked_at), more: w.runs_by_itself ? 'yes' : 'no', next: when(next(w.ticked_at)) }) }}} @else {{{ t('work.while_open', 'Due work is done while {app} is open, or by Run now') }}}</span></span>
        </div>
        <div class="wo-n">
          <a href="#waits" (click)="$event.preventDefault(); to('waits')"><b>{{ w.due }}</b>&ngsp;<span>{{ t('work.due_now', 'due now') }}</span></a>
          <a href="#waits" (click)="$event.preventDefault(); to('waits')"><b>{{ w.later }}</b>&ngsp;<span>{{ t('work.later', 'later') }}</span></a>
          @if (w.gave_up > 0) {<a class="bad" href="#gave-up" (click)="$event.preventDefault(); to('gave-up')"><b>{{ w.gave_up }}</b>&ngsp;<span>{{ t('work.gave_up_n', 'gave up') }}</span></a>} @else {<p><b>0</b>&ngsp;<span>{{ t('work.gave_up_n', 'gave up') }}</span></p>}
        </div>
      </section>
      @if (stuck()?.length) {
        <ul class="sheet wo-l" id="gave-up" [attr.aria-label]="t('work.gave_up', 'Gave up')">
          @for (j of stuck(); track j.id) {
            <li><span class="wo-j">
              @if (j.clash; as c) {
                <b>{{ t('work.not_unique', 'Couldn’t make {field} unique', { field: c.field }) }}</b>
                <span class="wo-c"><app-late>{{ t('work.share', '{n, number} {objects} share {value}', { n: c.records.length, objects: c.plural, value: c.value }) }}</app-late>@for (r of c.records; track r.id) {<a class="rchip" [routerLink]="['/o', r.object, r.id]"><app-tile [object]="r.object" size="xs" /><span>{{ r.name }}</span></a>}</span>
                <span class="meta">{{ t('work.change_one', 'Change one, then Retry · {when}', { when: when(j.failed_at) }) }}</span>
              } @else {
                <b>{{ j.what }}</b><app-late>{{ j.error || t('work.no_reason', 'It failed without saying why.') }}</app-late><span class="meta">{{ t('work.tries', '{n, plural, one {# try} other {# tries}} · {when}', { n: j.tries, when: when(j.failed_at) }) }}</span>
              }</span>
              <button type="button" class="btn sm" [disabled]="running()" (click)="retry(j)"><app-i m="refresh" [s]="16" />{{ t('work.retry', 'Retry') }}</button></li>
          }
        </ul>
      }
      @if (w.kinds.length) {
        <h2 class="fwl-h">{{ t('work.waits', 'What waits') }}</h2>
        <ul class="sheet wo-k" id="waits" [attr.aria-label]="t('work.waits', 'What waits')">
          @for (k of w.kinds; track k.what) {
            <li><span class="wo-j"><b>{{ k.what }}</b>@if (k.count > 1) {<span class="meta">{{ t('flow.page.waiting', '{n, number} waiting', { n: k.count }) }}</span>}@if (k.error) {<app-late>{{ k.error }}</app-late>}</span>
              <span class="wo-w meta">@if (k.ran_at && due(k.ran_at)) {<span>{{ t('flow.page.last_ran', 'Last ran {when}', { when: when(k.ran_at) }) }}</span>}<span [class.wo-due]="k.due">{{ !k.due ? t('work.next', 'Next {when}', { when: soon(k.next_at) }) : k.count > 1 ? t('work.n_due', '{n, number} due now', { n: k.due }) : t('work.due', 'Due now') }}</span></span></li>
          }
        </ul>
      }
    }
  `,
})
export class SetupWork {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly t = t;
  protected readonly mark = app.mark;
  protected readonly work = signal<Work | undefined>(undefined);
  protected readonly stuck = signal<Stuck[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly running = signal(false);

  constructor() {
    if (this.api.browser) this.load();
  }
  protected async load() {
    this.failed.set('');
    try {
      const [work, stuck] = await Promise.all([this.setup.work(), this.setup.gaveUp()]);
      this.work.set(work);
      this.stuck.set(stuck);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected to(id: string) { document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' }); }
  protected next(at: string) { return new Date(new Date(at).getTime() + 15 * 60_000).toISOString(); }
  protected soon(at: string) { return when(at).replace(/^(Today|Tomorrow)\b/, w => w.toLowerCase()); }
  protected due(at: string) { return at <= new Date().toISOString().slice(0, 19) + 'Z'; }
  protected async runNow() {
    this.running.set(true);
    try {
      const did = await this.setup.runNow();
      await this.load();
      this.toasts.show(t('work.did', '{n, plural, =0 {Nothing was due} one {Did # piece of work} other {Did # pieces of work}}{more, select, yes {. More is due} other {}}', { n: did.worked, more: did.more ? 'yes' : 'no' }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.running.set(false);
    }
  }
  protected async retry(j: Stuck) {
    try {
      await this.setup.retryJob(j.id);
      await this.runNow();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

