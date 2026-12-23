import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { Api, refusal } from '../api';
import { dayTime, list, since, span, when } from '../format';
import { parts, slot, t } from '../i18n';
import { Glyph, Late, Tile } from '../marks/marks';
import { RunDot, RunMark } from '../marks/marks-setup';
import { Done, FlowChange, Logged, Run, RunLine, SetupApi, runDots, runEnded, skipped } from '../setup/api';
import { ownTrigger, settles } from './kinds';
import { FlowPlace } from './place';
import { didSay } from './rail';
import { Words, condition } from './words';

@Component({
  selector: 'app-flow-log',
  imports: [Glyph, Late, RouterLink, RunMark, Tile, Words],
  template: `
    <div class="card fw-runs" role="region" [attr.aria-label]="t('flow.page.log', 'Log')">
      <div class="card-h">
        <p class="rn-key" role="group" [attr.aria-label]="t('flow.key', 'What a run’s dots say')">@for (k of key(); track k[0]) {<span><app-run [dots]="[k[0]]" />{{ k[1] }}</span>}</p>
        <select class="chip" [attr.aria-label]="t('flow.log.which', 'Which entries')" (change)="only.set($any($event.target).value); load()">@for (o of outcomes; track o[0]) {<option [value]="o[0]" [selected]="only() === o[0]">{{ o[1] }}</option>}</select>
      </div>
      @if (failed()) {
        <div class="state small" role="alert"><p>{{ failed() }}</p><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></div>
      } @else if (!entries()) {
        <ul class="rn" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<li class="rn-bone"><span class="skel" style="width:96px"></span><span class="grow"></span><span class="skel" style="width:70px"></span></li>}</ul>
      } @else if (!entries()!.length) {
        <div class="state small"><app-run [dots]="noDots" [label]="t('flow.page.no_runs', 'No runs yet')" /><p>{{ only() ? t('flow.log.none', 'Nothing of that kind.') : t('flow.page.not_run', 'It hasn’t run yet.') }}</p></div>
      } @else {
        <ul class="rn">
          @for (e of entries(); track e.run?.id ?? e.at + e.change?.did + $index) {
            @if (e.change; as c) {<li class="rn-ch"><app-i m="edit" [s]="14" /><span>{{ changed(c) }}</span><span class="grow"></span><span class="meta">{{ when(e.at) }}</span></li>}
            @if (e.run; as r) {
              <li [class.failed]="r.state === 'failed'">
                <button type="button" class="rn-h" [attr.aria-expanded]="seen() === r.id" (click)="see(r)">
                  <span class="rn-t"><b>{{ r.name || (r.record_id ? t('flow.page.hidden', 'A record you may not see') : t('flow.page.no_record', 'No record')) }}</b><span class="meta">@if (!flow()) {{{ r.flow }} · }{{ when(r.started_at) }}@if (r['started_by.name']; as who) { · {{ who }}}</span></span>
                  @if (r.step_count <= 24 && r.outcome !== 'unmet') {<app-run [dots]="runDots(r)" [label]="ended(r)[0]" />}
                  <span class="rn-e">
                    @switch (r.state) {
                      @case ('waiting') {<span class="rn-w"><app-i [m]="r.wake_at ? 'wait' : 'ask'" [s]="14" />{{ r.wake_at ? left(r.wake_at) : t('flow.page.answer', 'An answer') }}</span>}
                      @case ('running') {<span class="meta">{{ t('setup.run.running', 'Running') }}</span>}
                      @default {@if (ended(r); as x) {@if (x[1]) {<app-late>{{ x[0] }}</app-late>} @else {<span class="meta">{{ x[0] }}</span>}}}
                    }
                  </span>
                </button>
                @if (r.state === 'failed') {
                  <div class="rn-fail">
                    @if (r.fix) {
                      <p><b>{{ r.fix }}</b><br /><span class="meta">{{ t('flow.page.refused', 'The save was refused: “{why}”', { why: r.error }) }}</span></p>
                    } @else {
                      <p>{{ t('flow.step_n', 'Step {n}', { n: r.next_step + 1 }) }}<br />{{ r.error }}</p>
                    }
                    <div class="rn-a">
                      @if (r.fix || !r.can_retry) {
                        @if (flow()) {<button type="button" class="btn sm" [class.primary]="act() && r === first()" (click)="fix.emit(r)">{{ t('flow.page.fix', 'Fix step {n}', { n: r.next_step + 1 }) }}</button>}
                        @else {<a class="btn sm" [routerLink]="place.to(r.flow_id)" [queryParams]="{ step: r.next_step }">{{ t('flow.page.fix', 'Fix step {n}', { n: r.next_step + 1 }) }}</a>}
                        <button type="button" class="btn sm" [disabled]="!r.can_retry" [title]="r.retry_blocked ?? ''" (click)="retry(r)">{{ t('common.try_again', 'Try again') }}</button>
                      } @else {
                        @if (r.record_id && r.object) {<a class="btn sm" [class.primary]="act() && r === first()" [routerLink]="['/o', r.object, r.record_id]">{{ t('flow.page.open', 'Open the {object, lower}', { object: api.object(r.object)?.label }) }}</a>}
                        <button type="button" class="btn sm" [class.primary]="act() && r === first() && !(r.record_id && r.object)" (click)="retry(r)">{{ t('common.try_again', 'Try again') }}</button>
                        @if (!flow()) {<a class="btn quiet sm" [routerLink]="place.to(r.flow_id)" [queryParams]="{ step: r.next_step }">{{ t('flow.log.open', 'Open the flow') }}</a>}
                      }
                    </div>
                    @if (!r.can_retry && r.retry_blocked) {<p class="meta">{{ r.retry_blocked }}</p>}
                  </div>
                } @else if (r.state === 'waiting' && seen() !== r.id) {
                  <p class="rn-wait meta">{{ waitsFor(r) }}</p>
                }
                @if (seen() === r.id) {
                  <p class="rn-why"><app-i m="when" [s]="14" /><span>{{ startedWhy(r) }}</span></p>
                  @if (r.outcome !== 'unmet') {<ol class="rn-steps">
                    @for (line of trace(r); track line.i) {
                      <li [class.bad]="line.bad" [class.skip]="line.skip"><span class="rn-n">{{ line.i + 1 }}</span><span class="rn-d">@for (d of line.done; track $index) {@if (wrong(d); as w) {<app-late>{{ w }}</app-late>} @else {<span>{{ did(d) }}</span>}
                        @if (d.record_id && d.object && d.name) {<a class="rchip" [routerLink]="['/o', d.object, d.record_id]"><app-tile [object]="d.object" size="xs" /><span>{{ d.name }}</span></a>}
                        @if (d.unread?.length) {<app-late>{{ t('flow.unread', 'Nothing to write for {what}', { what: list(d.unread!) }) }}</app-late>}
                        @if (d.looped) {<app-late>{{ t('flow.looped', 'It would have set itself off: stopped') }}</app-late>}
                        @if (d.sent; as c) {<a [class]="'rn-sent ' + c.state" routerLink="/setup/api"><app-i [m]="c.state === 'sent' ? 'done' : c.state === 'failed' ? 'late' : c.state === 'held' ? 'held' : 'wait'" [s]="14" [b]="true" />{{ sentNow(c) }}</a>}} @empty {<span class="meta">{{ line.inner ? t('flow.log.did_each', 'Done for each') : t('flow.page.not_reached', 'Not reached') }}</span>}</span>
                        @if (line.each && linesOf(r, line.i); as each) {@if (each.length) {<ul class="rn-each" [attr.aria-label]="t('flow.log.each', 'For each')">@for (l of each; track l.id) {<li [class.bad]="!!wrong(l)">@if (l.about_name) {<a class="rchip" [routerLink]="['/o', l.about_object, l.about_id]"><app-tile [object]="l.about_object!" size="xs" /><span>{{ l.about_name }}</span></a>}<span>@if (wrong(l); as w) {<app-late>{{ w }}</app-late>} @else {{{ did(l) }}}</span></li>}
                          @if (lines().length % 100 === 0) {<li><button type="button" class="btn quiet sm" (click)="moreLines(r)">{{ t('common.more', 'More') }}</button></li>}</ul>}}</li>
                    }
                  </ol>}
                  @if (r.state === 'stopped' && r.steps.at(-1)?.held; as held) {
                    <p class="rn-why"><app-i m="blocks" [s]="14" /><span>@for (p of whyStopped; track $index) {@if (p.slot) {<app-words [words]="condition(api, r.object, held)" />} @else {{{ p.text }}}}</span></p>
                  } @else if (r.state === 'done') {
                    <p class="rn-why"><app-i m="done" [s]="14" /><span>{{ whyDone(r) }}</span></p>
                  }
                  <p class="rn-foot meta">@if (version() && r.version !== version()) {<span>{{ t('flow.page.ran_version', 'Ran version {n}', { n: r.version }) }}</span>}<span>@if (r.outcome !== 'unmet') {{{ t('flow.log.took', '{n, plural, one {# second} other {# seconds}} of work', { n: seconds(r) }) }}}</span><span class="grow"></span>@if (!flow()) {<a [routerLink]="place.to(r.flow_id)">{{ t('flow.log.open', 'Open the flow') }}</a>}@if (r.record_id && r.object && r.name) {<a [routerLink]="['/o', r.object, r.record_id]">{{ t('flow.page.open', 'Open the {object, lower}', { object: api.object(r.object)?.label }) }}</a>}</p>
                }
              </li>
            }
          }
        </ul>
        @if (next()) {<p class="fw-more"><button type="button" class="btn quiet sm" (click)="load(true)">{{ t('flow.log.older', 'Older') }}</button></p>}
      }
    </div>
  `,
})
export class FlowLog {
  readonly flow = input(0);
  protected readonly place = inject(FlowPlace);
  readonly version = input(0);
  readonly act = input(false);
  readonly fix = output<Run>();
  readonly first = signal<Run | undefined>(undefined);
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly when = when;
  protected readonly list = list;
  protected readonly runDots = runDots;
  protected readonly condition = condition;
  protected readonly noDots: RunDot[] = ['', '', '', ''];
  protected readonly only = signal('');
  protected readonly entries = signal<Logged[] | undefined>(undefined);
  protected readonly next = signal('');
  protected readonly failed = signal('');
  protected readonly seen = signal(0);
  protected readonly lines = signal<RunLine[]>([]);
  protected readonly whyStopped = parts('flow.why_stopped', 'Stopped: its record met {condition}', { condition: slot('condition') });
  protected readonly outcomes: [string, string][] = [['', t('flow.log.all', 'Everything')], ['failed', t('alerts.failed', 'Failed')], ['errors', t('flow.end.errors', 'Some errors')], ['loop', t('flow.end.loop', 'A loop')], ['held', t('flow.end.held', 'Held back')], ['nothing', t('flow.end.nothing', 'Nothing to do')], ['unmet', t('flow.end.unmet', 'Its If wasn’t met')], ['change', t('flow.log.changes', 'Changes to it')]];
  protected readonly key = computed(() => {
    const words: [RunDot, string][] = [['ok', t('flow.dot_done', 'done')], ['now', t('flow.dot_now', 'here now')], ['bad', t('flow.dot_failed', 'failed here')], ['skip', t('flow.dot_skipped', 'passed over')], ['', t('flow.dot_not_reached', 'not reached')]];
    const used = new Set((this.entries() ?? []).flatMap(e => (e.run ? runDots(e.run) : [])));
    return words.filter(([d]) => used.has(d));
  });

  constructor() {
    effect(() => {
      this.flow();
      if (this.api.browser) untracked(() => this.load());
    });
  }

  async load(more = false) {
    this.failed.set('');
    try {
      const page = await this.setup.flowLog(this.flow(), this.place.within(), this.only(), more ? this.next() : '');
      this.entries.update(was => (more ? [...(was ?? []), ...page.entries] : page.entries));
      this.next.set(page.next ?? '');
      if (!more && !this.only()) {
        const run = page.entries.find(e => e.run)?.run;
        this.first.set(run?.state === 'failed' ? run : undefined);
      }
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected see(r: Run) {
    this.seen.set(this.seen() === r.id ? 0 : r.id);
    this.lines.set([]);
    if (this.seen()) this.moreLines(r);
  }
  protected async moreLines(r: Run) {
    const got = await this.setup.runLines(r.id, this.lines().at(-1)?.id).catch(() => []);
    if (this.seen() === r.id) this.lines.update(was => [...was, ...got]);
  }

  protected changed(c: FlowChange) {
    return t('flow.log.changed', '{by} {what, select, on {switched {flow} on} off {switched {flow} off} made {made {flow}} removed {removed {flow}} address {gave {flow} a new address} other {saved a version of {flow}}}', {
      by: c.by ?? t('flow.someone', 'someone'), flow: this.flow() ? t('flow.log.it', 'it') : c.flow, what: c.address ? 'address' : c.is_active === true ? 'on' : c.is_active === false ? 'off' : c.did,
    });
  }
  protected ended(r: Run) { return runEnded(r.outcome || r.state); }
  protected whyDone(r: Run) {
    return ({ loop: t('flow.why_loop', 'It would have set flows off in a ring, and was stopped there.'), held: t('flow.why_held', 'It did as much as one run may.'), nothing: t('flow.why_nothing', 'None of its steps had anything to do.'), unmet: r.error ? t('flow.if_worn', 'What its If asks takes more work than somebody’s change may wait for, so it did nothing.') : t('flow.why_unmet', 'What its If asks didn’t hold, so it did nothing.'), errors: t('flow.why_errors', 'It went on past what couldn’t be done.') } as Record<string, string>)[r.outcome ?? ''] ?? t('flow.why_done', 'It ran to its last step.');
  }
  protected seconds(r: Run) { return Math.max(1, Math.round((r.worked_ms ?? 0) / 1000)); }
  protected left(until: string) { return span((new Date(until).getTime() - Date.now()) / 60_000); }
  protected waitsFor(r: Run) {
    const last = r.steps.at(-1);
    if (last?.waiting && last.step === r.next_step) return t('flow.waits_holds', 'Waits until its condition holds, until {when} at most', { when: since(last.waiting) });
    return r.wake_at ? t('flow.waits_until', 'Waits until {when}', { when: since(r.wake_at) }) : t('flow.waits_answer', '{did}, {when}. It waits for the answer.', { did: last?.did ?? t('flow.asked', 'Asked for an answer'), when: since(last?.at ?? r.started_at) });
  }
  protected sentNow(c: NonNullable<Done['sent']>) {
    return t('flow.sent_now', '{state, select, sent {Delivered{tries, plural, one {} other {, on try #}}} waiting {Tried again by itself, next {next}} held {Held: its address is paused} other {Not delivered}}',
      { state: c.state, tries: c.tries, next: c.next_at ? dayTime(c.next_at, true) : '' });
  }
  protected startedWhy(r: Run) {
    const c = r.cause ?? {}, who = r['started_by.name'] ?? '', o = this.api.object(r.object ?? '');
    if (c.hand) return t('flow.why_hand', 'Run by hand by {who}', { who: who || t('flow.someone', 'someone') });
    if (c.event === 'deleted' || c.event === 'restored') return t('flow.why_binned', '{event, select, deleted {It was deleted} other {It was restored}}{by, select, yes {, by {who}} other {}}.', { event: c.event, by: who ? 'yes' : 'no', who });
    switch (r.trigger) {
      case 'activity': return t('flow.why_activity', '{kind, select, email_in {Mail came in} email_out {Mail went out} call {A call was logged} meeting {A meeting was logged} other {A note was logged}}{said, select, yes {, saying {words}} other {}}{count, plural, =0 {} other {: # such in its days}}.',
        { kind: c.kind ?? '', said: c.words?.length ? 'yes' : 'no', words: list((c.words ?? []).map(w => `“${w}”`)), count: c.count ?? 0 });
      case 'date_near': case 'time_of_day': return t('flow.why_clock', 'Its day and hour came.');
      case 'by_hand': return t('flow.why_hand', 'Run by hand by {who}', { who: who || t('flow.someone', 'someone') });
      case 'called': return t('flow.why_called', 'Its address was called.');
      case 'set_up': return t('flow.why_set', '{name} was {did, select, made {made} removed {removed} other {changed}}{by, select, yes {, by {who}} other {}}.', { name: c.setup?.what === 'company' ? settles()[0][1] : `“${c.setup?.name}”`, did: c.setup?.did ?? '', by: who ? 'yes' : 'no', who });
      case 'linked': case 'unlinked': return t('flow.why_tied', 'It was {how, select, linked {linked} other {unlinked}}{by, select, yes {, by {who}} other {}}.', { how: r.trigger, by: who ? 'yes' : 'no', who });
    }
    const its = ownTrigger(r.trigger);
    if (its) return its.why(r);
    const fields = (r.changed ?? []).map(f => o?.fields.find(x => x.name === f)?.label ?? f);
    return fields.length ? t('flow.why_changed', '{fields} changed{by, select, yes {, by {who}} other {}}.', { fields: list(fields), by: who ? 'yes' : 'no', who }) : t('flow.why_made', 'It was made{by, select, yes {, by {who}} other {}}.', { by: who ? 'yes' : 'no', who });
  }
  protected trace(r: Run) {
    return Array.from({ length: r.step_count }, (_, i) => {
      const done = r.steps.filter(d => d.step === i);
      return { i, done, inner: !!r.inner_steps?.includes(i), each: done.some(d => d.said?.key.startsWith('flow.did.each')), bad: done.some(d => !!this.wrong(d)), skip: done.some(d => !!skipped(d)) };
    }).filter(l => l.done.length || r.state !== 'done');
  }
  protected linesOf(r: Run, i: number) {
    const next = Math.min(...r.steps.filter(d => d.step > i).map(d => d.step), Infinity);
    return this.lines().filter(l => l.step > i && l.step < next);
  }
  protected wrong(d: Done) { return d.fix || d.error || (d.wrong ? this.did(d) : ''); }
  protected did(d: Done) { return d.held !== undefined ? t('flow.stopped_here', 'Stopped here') : didSay(d).replace(/\d{4}-\d\d-\d\dT[\d:]+Z/, at => when(at)); }
  protected async retry(r: Run) {
    try {
      const again = await this.setup.retryRun(r.id);
      this.entries.update(all => all?.map(x => (x.run?.id === r.id ? { ...x, run: again } : x)));
      this.toasts.show(t('flow.page.again', 'Trying it again'));
      await this.setup.runNow();
      this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}
