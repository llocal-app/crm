import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Api, Rec, refusal } from '../base/api';
import { Dialog } from '../base/form/form';
import { called } from '../base/format';
import { plural } from '../plural';
import { Glyph, Priority, Status, Was } from '../base/marks/marks';
import { Toasts } from '../ui';
import { t } from '../base/i18n';
import { Said, Support, dated } from './support';

const listed = ['number', 'subject', 'stage_id', 'priority', 'contact_id', 'account_id', 'updated_at', 'created_at', 'solved_at', 'merged_into_id', 'description'];

/**
 * Another case, found by its number or by words of its subject; the customer's other cases
 * are offered before anything is typed.
 *
 *   <app-case-pick [not]="[id]" [offer]="others" (picked)="into.set($event)" />
 */
@Component({
  selector: 'app-case-pick',
  imports: [Status],
  template: `
    <input class="in" type="search" autofocus aria-label="Find a case" placeholder="A number, or words of the subject" [value]="q()" #box (input)="seek(box.value)" />
    <div class="cp-list" role="listbox" aria-label="Cases">
      @for (c of shown(); track c['id']) {
        <button type="button" class="cp-opt" role="option" aria-selected="false" (click)="picked.emit(c)">
          <span><span class="t">{{ c['subject'] }}</span><span class="meta">{{ called(c['number']) }} · {{ c['contact_id.name'] ?? c['account_id.name'] ?? '' }} · {{ dated(c) }}</span></span>
          <app-status [tone]="api.tone(c['stage_id'])">{{ c['stage_id.name'] }}</app-status>
        </button>
      } @empty {
        @if (sought()) {<p class="dk-none">{{ q() ? 'No case has these words' : 'Type to find a case' }}</p>}
      }
    </div>
  `,
})
export class CasePick {
  /** The cases that cannot be picked: the one being merged or linked. */
  readonly not = input<number[]>([]);
  readonly offer = input<Rec[]>([]);
  readonly picked = output<Rec>();
  protected readonly api = inject(Api);
  protected readonly called = called;
  protected readonly dated = dated;
  protected readonly q = signal('');
  private readonly found = signal<Rec[]>([]);
  protected readonly sought = signal(true);
  protected readonly shown = computed(() => (this.q().trim() ? this.found() : this.offer()).filter(c => !this.not().includes(c['id']) && c['merged_into_id'] == null));
  private seeks = 0;

  protected async seek(q: string) {
    this.q.set(q);
    const mine = ++this.seeks, words = q.trim().replace(/^#/, '');
    if (!words) return;
    this.sought.set(false);
    const got = /^\d+$/.test(words) ? await this.api.list('case', { filters: [{ field: 'number', op: 'contains', value: words }], fields: listed, sort: ['-updated_at'], limit: 8 }) : await this.api.list('case', { q: words, fields: listed, limit: 8 });
    if (mine !== this.seeks) return;
    this.found.set(got.records);
    this.sought.set(true);
  }
}

/**
 * Merging two cases, with the picture of what will happen before it does: which one stays,
 * which is folded in and closed, whose messages move, and that it cannot be undone.
 *
 *   <app-merge [from]="rec" [offer]="others" (merged)="open($event)" (closed)="merging.set(false)" />
 */
@Component({
  selector: 'app-merge',
  imports: [CasePick, Dialog, Glyph, Priority, Status, Was],
  template: `
    <app-dialog [open]="true" [wide]="true" (closed)="closed.emit()">
      <span head class="sv-head"><app-i m="merge" /><h2>Merge cases</h2></span>
      <div class="dialog-body mg">
        @if (!other()) {
          <app-case-pick [not]="[from()['id']]" [offer]="offer()" (picked)="other.set($event)" />
        } @else {
          <div class="mg-pic" role="img" [attr.aria-label]="called(goes()['number']) + ' is folded into ' + called(stays()['number']) + ', which stays'">
            <div class="mg-c goes">
              <span class="meta">{{ called(goes()['number']) }}<app-was [old]="goes()['stage_id.name']">Closed</app-was></span>
              <b>{{ goes()['subject'] }}</b>
              <span class="mg-bubbles">@for (m of said(goes()['id']); track m.id) {<i [class.theirs]="m.kind === 'customer'"></i>}<small>{{ plural(said(goes()['id']).length, 'message') }}</small></span>
            </div>
            <div class="mg-mid"><app-i m="then" [b]="true" /></div>
            <div class="mg-c stays">
              <span class="meta">{{ called(stays()['number']) }}<app-status [tone]="api.tone(stays()['stage_id'])">{{ stays()['stage_id.name'] }}</app-status></span>
              <b>{{ stays()['subject'] }}</b>
              <span class="mg-bubbles">@for (m of said(stays()['id']); track m.id) {<i [class.theirs]="m.kind === 'customer'"></i>}@for (m of said(goes()['id']); track m.id) {<i class="moved" [class.theirs]="m.kind === 'customer'"></i>}<small>{{ plural(said(stays()['id']).length + said(goes()['id']).length, 'message') }}</small></span>
            </div>
          </div>
          <!-- What the picture's shapes mean, under it: nothing in it is told only by its look. -->
          <p class="mg-key mg-bubbles" [attr.aria-label]="t('merge.key', 'What the shapes mean')"><span><i></i>{{ t('merge.key_ours', 'Ours') }}</span><span><i class="theirs"></i>{{ t('merge.key_theirs', 'The customer’s') }}</span><span><i class="moved"></i>{{ t('merge.key_moved', 'Moves over') }}</span></p>
          <div class="mg-keep">
            <button type="button" class="btn sm quiet" (click)="swapped.set(!swapped())"><app-i m="merge" [s]="16" />Keep {{ called(goes()['number']) }} instead</button>
            @if (!into()) {<button type="button" class="btn sm quiet" (click)="other.set(undefined); swapped.set(false)">Pick another case</button>}
          </div>
          <ul class="mg-says">
            <li><app-i m="chat" [s]="18" />{{ plural(said(goes()['id']).length, 'message') }} of {{ called(goes()['number']) }} {{ said(goes()['id']).length === 1 ? 'shows' : 'show' }} on {{ called(stays()['number']) }}, in order</li>
            <li><app-i m="reply" [s]="18" />What the customer writes to either lands on {{ called(stays()['number']) }}</li>
            @if (raised(); as p) {<li><app-priority [level]="p" />{{ t('merge.keeps_priority', '{number} becomes {priority}, the higher of the two', { number: called(stays()['number']), priority: p }) }}</li>}
            <li><app-i m="blocks" [s]="18" />It can’t be undone</li>
          </ul>
          <!-- Two customers' cases: said where the agent is looking, before the press that does it. -->
          @if (apart(); as names) {<p class="mg-apart" role="alert"><app-i m="people" [s]="18" />{{ t('merge.two_customers', 'These are two customers’ cases: {one} and {other}. Each still reads only their own messages.', { one: names[0], other: names[1] }) }}</p>}
          @if (wrong()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ wrong() }}</p>}
        }
      </div>
      <footer class="dialog-foot">
        <span class="grow"></span>
        <button type="button" class="btn quiet" (click)="closed.emit()">Cancel</button>
        <button type="button" class="btn primary" [disabled]="!other() || busy()" (click)="merge()">{{ apart() ? t('merge.anyway', 'Merge anyway') : 'Merge' }}</button>
      </footer>
    </app-dialog>
  `,
})
export class Merge {
  readonly from = input.required<Rec>();
  /** The case to merge with, when it is already known: two ticked in the queue. */
  readonly into = input<Rec>();
  /** The customer's other cases: the likeliest to be the same thing. */
  readonly offer = input<Rec[]>([]);
  /** The case that stayed. */
  readonly merged = output<number>();
  readonly closed = output();
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  protected readonly called = called;
  protected readonly plural = plural;
  protected readonly other = signal<Rec | undefined>(undefined);
  protected readonly swapped = signal(false);
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  private readonly talks = signal(new Map<number, Said[]>());
  protected readonly goes = computed(() => (this.swapped() ? this.other()! : this.from()));
  protected readonly stays = computed(() => (this.swapped() ? this.from() : this.other()!));
  protected readonly t = t;
  private readonly toasts = inject(Toasts);
  /** Two customers: their names, when the cases are not one customer's. */
  protected readonly apart = computed(() => {
    const a = this.from(), b = this.other(), who = (c: Rec) => (c['contact_id.name'] ?? c['supplied_name'] ?? c['account_id.name'] ?? '') as string;
    return b && (a['contact_id'] ?? null) !== (b['contact_id'] ?? null) && who(a) && who(b) ? [who(a), who(b)] : undefined;
  });
  /** The priority the case that stays takes from the one folded in, when that one's is higher (later in the list, Low to Urgent): it keeps the higher of the two. */
  protected readonly raised = computed(() => {
    const order = (this.api.field('case', 'priority')?.values ?? []).map(v => v.value), rank = (c: Rec) => order.indexOf(c['priority'] ?? 'Normal');
    return this.other() && rank(this.goes()) > rank(this.stays()) ? (this.goes()['priority'] as string) : undefined;
  });

  constructor() {
    effect(() => {
      const into = this.into();
      untracked(() => into && this.other.set(into));
    });
    // Each side's messages are drawn: one bar a message, the customer's tinted. What a customer said as a case was taken
    // by phone is the first of them, as it is in the conversation, though no message carries it.
    effect(() => {
      for (const c of [this.from(), this.other()]) {
        if (!c || untracked(this.talks).has(c['id'])) continue;
        this.desk.conversation(c['id']).then(t => {
          const items = t.items.filter(i => !/merged into/.test(i.body)), opening = String(c['description'] ?? '').trim();
          const first = opening && !items.some(i => i.kind === 'customer' && i.body.trim() === opening) ? [{ id: 0, kind: 'customer' } as Said] : [];
          this.talks.update(all => new Map(all).set(c['id'], [...first, ...items]));
        });
      }
    });
  }

  protected said(id: number) { return this.talks().get(id) ?? []; }

  protected async merge() {
    this.busy.set(true);
    try {
      const raised = this.raised(), number = called(this.stays()['number']);
      await this.desk.merge(this.goes()['id'], this.stays()['id']);
      this.toasts.show(raised ? t('merge.merged_raised', 'Merged into {number}, now {priority}', { number, priority: raised }) : t('merge.merged', 'Merged into {number}', { number }));
      this.merged.emit(this.stays()['id']);
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
