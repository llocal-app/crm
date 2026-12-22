import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AgentLine } from './base/agent/line';
import { Api, refusal } from './base/api';
import { Glyph, Meaning, Status } from './base/marks/marks';
import { t } from './base/i18n';
import { Automation, ImportCheck, ImportPlan, SetupApi } from './base/setup/api';
import { MoveTrack, agentReads, rebuildKinds, sourceIn, sourceOf, titleOf, trackOf } from './base/import/track';
import { Toasts } from './ui';

/** Where a draft opens here. */
const opens: Record<string, (id: string, object: string) => string[]> = {
  flow: id => ['/setup/flows', id], view: (_, object) => ['/o', object], report: id => ['/reports', id], macro: () => ['/setup/mail'], sla: () => ['/setup/promises'],
  dashboard: id => ['/dashboards', id], sequence: () => ['/sequences'], template: () => ['/templates'], form: () => ['/setup/forms'], rule: () => ['/setup/objects'],
};
/** Where each kind is made by hand here, when it can't be drafted. */
const made: Record<string, string> = {
  flow: '/setup/flows', rule: '/setup/objects', approval: '/setup/flows', report: '/reports', dashboard: '/dashboards', macro: '/setup/mail', sla: '/setup/promises', form: '/setup/forms',
  sequence: '/sequences', template: '/templates',
};

/**
 * To rebuild: everything the old system did that doesn't move as a record, each said in plain
 * words, by kind. What maps is drafted here switched off, for an Admin to look at and turn on;
 * the rest says where it is made by hand.
 */
@Component({
  selector: 'app-setup-rebuild',
  styleUrls: ['./base/import/import.css', './base/import/pull.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [AgentLine, Glyph, MoveTrack, RouterLink, Status],
  template: `
    @let p = plan();
    <header class="su-head mv-head"><a class="btn quiet icon" [routerLink]="['/setup/import', id()]" [attr.aria-label]="t('rebuild.back', 'Back to the move')"><app-i m="back" [s]="18" /></a>
      <h1>{{ t('move.rebuild', 'To rebuild') }}</h1>@if (p) {<span class="meta mv-past">{{ titleOf(p.run) }}</span>}</header>
    <div class="mv">
      @if (failed()) {
        <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('rebuild.load_failed', 'This didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
      } @else if (!p) {
        <div class="card" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2, 3]; track b) {<span class="skel" [style.width.%]="35 + b * 12"></span>}</div>
      } @else {
        <app-move-track [steps]="steps()" />
        @if (!p.not_moved.length && p.run.is_pull) {
          <div class="card state"><app-i m="agent" [s]="24" /><h2>{{ t('rebuild.none_listed', 'Nothing listed') }}</h2><p>{{ agentReads(p.run) }}</p>
            <app-agent-line for="rebuild" [quiet]="false" /></div>
        } @else if (!p.not_moved.length) {
          <div class="card state"><app-i m="done" [s]="24" /><h2>{{ t('rebuild.none', 'Nothing to rebuild') }}</h2><p>{{ t('rebuild.none.what', '{source} had no automation, view or report of its own to list: everything it held came as records.', { source: sourceOf(p.run) }) }}</p>
            <a class="btn primary" [routerLink]="['/setup/import', id()]">{{ t('rebuild.back', 'Back to the move') }}</a></div>
        } @else {
          <section class="card mv-now" [attr.aria-label]="t('rebuild.drafts', 'Drafts')">
            <h2>{{ t('rebuild.title', '{n, plural, one {# thing {source} did that isn’t a record} other {# things {source} did that aren’t records}}', { n: p.not_moved.length, source: sourceIn(p.run) }) }}</h2>
            <p>{{ t('rebuild.what', 'Each is listed below with what it did. Where this CRM has something like it, a draft is made here, switched off, so nothing runs until you have read it and turned it on; the rest you make by hand, where each line says.') }}</p>
            <div class="mv-act">
              @if (draftable(); as n) {
                <button type="button" class="btn primary" [disabled]="busy()" (click)="draft()"><app-i m="edit" [s]="18" />{{ t('rebuild.draft', '{n, plural, one {Draft the 1 that can be, switched off} other {Draft the # that can be, switched off}}', { n }) }}</button>
              }
              @if (draftedCount(); as n) {<span class="mv-chip">{{ t('rebuild.drafted_n', '{n, plural, one {# drafted} other {# drafted}}', { n }) }}</span>}
              @if (byHand(); as n) {<span class="mv-chip">{{ t('rebuild.by_hand_n', '{n, plural, one {# to make by hand} other {# to make by hand}}', { n }) }}</span>}
              <app-agent-line for="rebuild" />
            </div>
          </section>
          @for (g of groups(); track g.kind) {
            <section class="card" [attr.aria-label]="g.name">
              <h2><app-i [m]="g.glyph" [s]="18" />{{ g.name }}<span class="meta">{{ g.items.length }}</span></h2>
              <ul class="pl-list">
                @for (a of g.items; track a.i) {
                  <li [class.off]="a.a.is_active === false">
                    <span class="pl-t"><b>{{ a.a.name }}</b>@if (a.a.does) {<span>{{ a.a.does }}</span>}@if (whyNot(g.kind, a.a, a.i); as why) {<span class="meta">{{ why }}</span>}</span>
                    <span class="pl-s">
                      @if (a.a.is_active === false) {<app-status tone="closed">{{ t('rebuild.was_off', 'Was off there') }}</app-status>}
                      @if (drafted(a.i); as d) {
                        @if (d.startsWith('none')) {@if (where(g.kind, a.a); as to) {<a class="btn quiet small" [routerLink]="to">{{ t('rebuild.by_hand', 'Make it by hand') }}<app-i m="go" [s]="14" /></a>}}
                        @else if (link(d, a.a); as to) {<a class="btn small" [routerLink]="to">{{ t('rebuild.open_draft', 'Open the draft') }}<app-i m="go" [s]="14" /></a>} @else {<app-status tone="hold">{{ t('rebuild.drafted', 'Drafted, off') }}</app-status>}
                      } @else if (a.a.draft && !leftOut(a.a)) {<app-status tone="open">{{ t('rebuild.can', 'Can be drafted') }}</app-status>}
                      @else if (g.kind === 'team') {<span class="meta">{{ t('rebuild.team', 'Teams are made at llocal') }}</span>}
                      @else if (where(g.kind, a.a); as to) {<a class="btn quiet small" [routerLink]="to">{{ t('rebuild.by_hand', 'Make it by hand') }}<app-i m="go" [s]="14" /></a>}
                    </span>
                  </li>
                }
              </ul>
            </section>
          }
        }
      }
    </div>
  `,
})
export class SetupRebuild {
  readonly id = input.required<string>();
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly titleOf = titleOf;
  protected readonly sourceOf = sourceOf;
  protected readonly sourceIn = sourceIn;
  protected readonly agentReads = agentReads;
  protected readonly plan = signal<ImportPlan | undefined>(undefined);
  protected readonly check = signal<ImportCheck | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  protected readonly steps = computed(() => trackOf(this.plan()?.run, this.plan(), this.check()));
  protected readonly groups = computed(() => {
    const order = Object.keys(rebuildKinds), out: { kind: string; glyph: Meaning; name: string; items: { a: Automation; i: number }[] }[] = [];
    (this.plan()?.not_moved ?? []).forEach((a, i) => {
      const kind = rebuildKinds[a.kind] ? a.kind : 'flow';
      let g = out.find(x => x.kind === kind);
      if (!g) out.push((g = { kind, glyph: rebuildKinds[kind][0], name: rebuildKinds[kind][1](), items: [] }));
      g.items.push({ a, i });
    });
    return out.sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind));
  });
  /** What the button offers is what it can do: a draft of something about an object the mapping left out is never offered. */
  protected readonly draftable = computed(() => (this.plan()?.not_moved ?? []).filter((a, i) => a.draft && !this.drafted(i) && !this.leftOut(a)).length);
  protected readonly draftedCount = computed(() => Object.values(this.plan()?.drafted ?? {}).filter(d => !d.startsWith('none')).length);
  protected readonly byHand = computed(() => (this.plan()?.not_moved ?? []).filter((a, i) => !a.draft || this.drafted(i)?.startsWith('none') || (!this.drafted(i) && this.leftOut(a))).length);

  constructor() {
    effect(() => {
      this.id();
      if (this.api.browser) untracked(() => this.load());
    });
  }
  protected drafted(i: number) { return this.plan()?.drafted?.[i]; }
  /** Why a thing can't be drafted, or can't be made here at all: said under what it did, so every row's act stands alone on its right. */
  protected whyNot(kind: string, a: Automation, i: number) {
    if (a.note) return a.note;
    const d = this.drafted(i), why = d?.startsWith('none') ? d.slice(5) : !d && a.draft && this.leftOut(a) ? 'object' : '';
    if (why) return t('rebuild.could_not', 'Couldn’t be drafted: {why, select, object {what it is about was left out of the move} fields {none of its columns are fields here} refused {this CRM refused it as it stands} other {it holds nothing to draft from}}', { why });
    return kind === 'view' && !d && !a.draft && !this.where(kind, a) ? t('rebuild.nowhere', 'A view is made on the list of what it shows, and that was left out of the move') : '';
  }
  /** Whether what a draft would be about was left out of the move, or went to timelines or files: nothing here to make it on. */
  protected leftOut(a: Automation) {
    const to = this.plan()?.mapping?.objects?.find(o => o.source === a.draft?.object)?.to;
    return !to || to === 'activity' || to === 'file';
  }
  /** Where a thing of a kind is made by hand: its page in Setup, or for a view the list of what it was a view of. */
  protected where(kind: string, a: Automation): string | string[] | undefined {
    const to = this.plan()?.mapping?.objects?.find(o => o.source === a.object)?.to;
    return kind === 'view' ? (to && this.api.object(to) ? ['/o', to] : undefined) : made[kind];
  }
  protected link(d: string, a: Automation) {
    const [kind, id] = d.split(':');
    return opens[kind]?.(id, this.plan()?.mapping.objects.find(o => o.source === a.draft?.object)?.to ?? '');
  }
  protected async load() {
    this.failed.set('');
    try {
      const plan = await this.setup.importPlan(+this.id());
      const check = plan.run.state === 'ready' || plan.run.state === 'done' ? await this.setup.importCheck(plan.run.id) : undefined;
      this.plan.set(plan);
      this.check.set(check);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected async draft() {
    this.busy.set(true);
    try {
      const before = this.draftedCount(), asked = this.draftable();
      this.plan.set(await this.setup.draftRebuild(+this.id()));
      const n = this.draftedCount() - before;
      this.toasts.show(t('rebuild.made', '{n, plural, =0 {None could be drafted} one {# draft made, switched off} other {# drafts made, switched off}}{left, plural, =0 {} one {; # couldn’t be, and is to make by hand} other {; # couldn’t be, and are to make by hand}}', { n, left: asked - n }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}
