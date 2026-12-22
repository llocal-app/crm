import { Component, computed, inject, input, linkedSignal, resource, signal } from '@angular/core';
import { Api, refusal } from '../../base/api';
import { Day } from '../../base/form/day';
import { dayTime, isoDay, span, today } from '../../base/format';
import { Part, parts, slot, t } from '../../base/i18n';
import { Face, Glyph, Meaning, TaskMark } from '../../base/marks/marks';
import { RecordApi } from '../../base/record/api';
import { NoteBox, WritingForm, WritingKinds } from '../../base/talk/writing';
import { MailApi } from '../../mail-api';
import { SalesApi } from '../../sales-api';
import { Toasts } from '../../ui';
import { FreeTimes } from '../free';
import { MailComposer } from '../mail';
import type { Sold } from './sold';

const glyphs: Record<string, Meaning> = { call: 'call', email: 'mail', meeting: 'meeting', other: 'task' };
const iso = (at: Date) => at.toISOString().slice(0, 19) + 'Z';
const soon = () => { const d = new Date(Date.now() + 3_600_000); return `${isoDay(d)}T${String(d.getHours()).padStart(2, '0')}:00`; };

export class Drafts {
  private readonly api = inject(Api);
  readonly called = signal<number | undefined>(undefined);
  readonly who = linkedSignal({ source: () => this.called() ?? this.kind.people()[0]?.id ?? 0, computation: id => id });
  readonly owner = linkedSignal({ source: () => this.api.me()?.id ?? 0, computation: id => id });
  readonly outcomes = [t('composer.reached', 'Reached'), t('composer.no_answer', 'No answer'), t('composer.left_message', 'Left a message')];
  readonly outcome = signal(this.outcomes[0]);
  readonly minutes = signal('');
  readonly then = signal('');
  readonly follow = signal(false);
  readonly due = signal(today(1));
  readonly subject = signal('');
  readonly types = computed(() => (this.api.field('task', 'type')?.values ?? []).flatMap(v => (glyphs[v.value.toLowerCase()] ? [{ ...v, glyph: glyphs[v.value.toLowerCase()] }] : [])));
  readonly type = linkedSignal({ source: () => this.types()[0]?.value, computation: type => type });
  readonly start = signal(soon());
  readonly when = signal('');
  readonly byHand = signal(false);
  readonly length = signal(30);
  readonly where = signal('');
  readonly zoom = signal(false);
  readonly asked = signal<{ key: string; name: string }[]>([]);
  readonly kept = signal<number | undefined>(undefined);
  constructor(private readonly kind: Sold) {}

  clear() {
    this.subject.set(''); this.then.set(''); this.follow.set(false); this.minutes.set(''); this.where.set(''); this.asked.set([]); this.when.set(''); this.zoom.set(false);
  }
}

@Component({
  selector: 'app-writing-mail',
  imports: [MailComposer, WritingKinds],
  host: { style: 'display:contents' },
  template: `
    @let page = kind().page;
    <div class="cmpf cmpf-mail">
      @if (sheet()) {<app-writing-kinds [kind]="kind()" />}
      <app-mail [object]="page.object()" [id]="page.rec()!['id']" [people]="kind().people()" (done)="page.writing.set(''); page.wrote()" (closed)="page.writing.set('')" (filed)="page.tick.set(page.tick() + 1)" />
    </div>
  `,
})
export class Mailing {
  readonly kind = input.required<Sold>();
  readonly sheet = input(false);
}

@Component({
  selector: 'app-writing-call',
  imports: [Day, Face, Glyph, NoteBox, TaskMark, WritingForm],
  host: { style: 'display:contents' },
  template: `
    @let d = draft();
    <app-writing #w [kind]="kind()" [sheet]="sheet()" [label]="t('composer.log_call', 'Log call')" [attach]="true" [send]="send">
      <div class="cmpf-h"><app-i m="call" [s]="18" />
        @for (p of title(); track $index) {
          @if (p.slot) {<label class="chip pickc"><app-face [name]="whoName()" size="sm" /><select [attr.aria-label]="t('composer.who_with', 'Who it was with')" #with (change)="d.who.set(+with.value)">@for (p of people(); track p.id) {<option [value]="p.id" [selected]="p.id === d.who()">{{ p.name }}</option>}<option value="0" [selected]="!d.who()">{{ t('composer.someone_else', 'Someone else') }}</option></select><app-i m="opens" [s]="12" [b]="true" /></label>}
          @else {<span>{{ p.text }}</span>}
        }
        <span class="grow"></span>
        <label class="mins"><input inputmode="numeric" [attr.aria-label]="t('composer.minutes', 'Minutes it took')" placeholder="0" [value]="d.minutes()" #m (input)="d.minutes.set(m.value)" />{{ t('composer.m', 'm') }}</label>
      </div>
      <div class="seg" role="radiogroup" [attr.aria-label]="t('composer.outcome', 'How it went')">
        @for (o of d.outcomes; track o) {<button type="button" role="radio" [class.on]="d.outcome() === o" [attr.aria-checked]="d.outcome() === o" (click)="d.outcome.set(o)">{{ o }}</button>}
      </div>
      @if (dueCall(); as due) {<button type="button" class="cl-done" [attr.aria-pressed]="closing()" (click)="d.kept.set(closing() ? due['id'] : undefined)"><app-task [done]="closing()" /><span>{{ t('composer.call_done', 'Done: {task}', { task: due['subject'] }) }}</span></button>}
      <app-note-box [kind]="kind()" [label]="t('composer.was_said', 'What was said')" [hint]="t('composer.was_said', 'What was said')" [error]="w.errors()['body'] || w.errors()['mentions']" />
      <div class="then"><app-task /><input class="chip chipin grow" [attr.aria-label]="t('composer.follow_task', 'Follow-up task')" [placeholder]="t('composer.follow_up', 'Follow up')" [value]="d.then()" #then (input)="d.then.set(then.value); d.follow.set(!!then.value.trim())" />
        <app-day class="chip pickc" [label]="t('composer.follow_due', 'Follow-up due')" [value]="d.due()" (changed)="d.due.set($event ?? '')" />
        <label class="swl">{{ t('composer.add_this_task', 'Add this task') }}<button type="button" role="switch" class="sw" [class.on]="d.follow()" [attr.aria-checked]="d.follow()" [attr.aria-label]="t('composer.add_this_task', 'Add this task')" (click)="d.follow.set(!d.follow())"></button></label>
      </div>
    </app-writing>
  `,
})
export class Calling {
  readonly kind = input.required<Sold>();
  readonly sheet = input(false);
  private readonly records = inject(RecordApi);
  private readonly sales = inject(SalesApi);
  protected readonly t = t;
  protected readonly draft = computed(() => this.kind().talk.drafts);
  protected readonly people = computed(() => this.kind().people());
  protected readonly title = computed<Part[]>(() => (this.people().length ? parts('composer.call_with', 'Call with {who}', { who: slot('who') }) : [{ text: t('composer.k_call', 'Call') }]));
  protected readonly whoName = computed(() => this.people().find(p => p.id === this.draft().who())?.name ?? null);
  protected readonly dueCall = computed(() => this.kind().talk.next().find(x => x['kind'] === 'task' && String(x['type']).toLowerCase() === 'call' && x['who_id'] != null && x['who_id'] === this.draft().who() && !x['completed_at']));
  protected readonly closing = computed(() => !!this.dueCall() && this.draft().kept() !== this.dueCall()!['id']);

  protected readonly send = async () => {
    const { page, talk } = this.kind(), d = this.draft(), who = this.people().find(p => p.id === d.who()), minutes = parseInt(d.minutes(), 10), done = this.closing() && this.dueCall()!['id'], then = d.then().trim();
    await this.records.log(page.object(), page.rec()!['id'], {
      kind: 'call', ...talk.said(), subject: who?.name ?? '', who: who ? [who.id] : [], outcome: d.outcome(), ...(minutes > 0 ? { duration_seconds: minutes * 60 } : {}),
      ...(d.follow() && then ? { task: { subject: then, due_date: d.due() || null } } : {}),
    });
    if (done) await this.sales.complete(done);
    talk.clear();
  };
}

@Component({
  selector: 'app-writing-task',
  imports: [Day, Face, Glyph, TaskMark, WritingForm],
  host: { style: 'display:contents' },
  template: `
    @let d = draft();
    <app-writing #w [kind]="kind()" [sheet]="sheet()" [label]="t('composer.add_task', 'Add task')" [send]="send">
      <div class="cmpf-h"><app-task /><input class="cmpf-s" data-first [attr.aria-label]="t('composer.k_task', 'Task')" [placeholder]="t('composer.to_do', 'What is to be done')" [value]="d.subject()" #s (input)="d.subject.set(s.value)" [class.invalid]="!!w.errors()['subject']" /></div>
      @if (w.errors()['subject']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
      <div class="cmpf-row">
        <span class="seg" role="radiogroup" [attr.aria-label]="t('composer.task_kind', 'Kind of task')">
          @for (k of d.types(); track k.value) {<button type="button" role="radio" [class.on]="d.type() === k.value" [attr.aria-checked]="d.type() === k.value" [attr.aria-label]="k.label" [title]="k.label" (click)="d.type.set(k.value)"><app-i [m]="k.glyph" [s]="16" /></button>}
        </span>
        <app-day class="chip pickc" [label]="t('composer.due', 'Due')" [value]="d.due()" (changed)="d.due.set($event ?? '')" />
        @if (!api.cat()?.alone) {
          <label class="chip pickc"><app-face [name]="api.people().get(d.owner())" size="sm" /><select [attr.aria-label]="t('composer.assigned', 'Assigned to')" #o (change)="d.owner.set(+o.value)">@for (p of api.people(); track p[0]) {<option [value]="p[0]" [selected]="p[0] === d.owner()">{{ p[1] }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
        }
      </div>
    </app-writing>
  `,
})
export class Tasking {
  readonly kind = input.required<Sold>();
  readonly sheet = input(false);
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  protected readonly t = t;
  protected readonly draft = computed(() => this.kind().talk.drafts);

  protected readonly send = async (): Promise<Record<string, string> | void> => {
    const d = this.draft(), subject = d.subject().trim();
    if (!subject) return { subject: t('composer.say_to_do', 'Say what is to be done.') };
    await this.sales.addTask({ subject, type: d.type(), due_date: d.due() || null, ...this.kind().subject(), ...(d.owner() ? { owner_id: d.owner() } : {}) });
    this.kind().talk.clear();
  };
}

@Component({
  selector: 'app-writing-event',
  imports: [Face, FreeTimes, Glyph, WritingForm],
  host: { style: 'display:contents' },
  template: `
    @let d = draft();
    <app-writing #w [kind]="kind()" [sheet]="sheet()" [label]="t('composer.add_event', 'Add event')" [send]="send">
      <div class="cmpf-h"><app-i m="event" [s]="18" /><input class="cmpf-s" data-first [attr.aria-label]="t('composer.k_event', 'Event')" [placeholder]="t('composer.happening', 'What is happening')" [value]="d.subject()" #s (input)="d.subject.set(s.value)" [class.invalid]="!!w.errors()['subject']" /></div>
      @if (w.errors()['subject']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
      @if (d.byHand()) {
        <div class="cmpf-row"><label class="chip pickc"><input type="datetime-local" [attr.aria-label]="t('record.booking_starts', 'Starts')" [value]="d.start()" #st (change)="d.start.set(st.value)" /></label><button type="button" class="btn quiet sm" (click)="d.byHand.set(false)">{{ t('record.booking_free', 'Free times') }}</button></div>
      } @else {
        <app-free [minutes]="d.length()" [colleagues]="guests()" [value]="d.when()" (picked)="d.when.set($event)" />
      }
      <div class="cmpf-row">
        <label class="chip pickc"><select [attr.aria-label]="t('composer.how_long', 'How long')" #l (change)="d.length.set(+l.value)">@for (n of [15, 30, 45, 60, 90, 120]; track n) {<option [value]="n" [selected]="n === d.length()">{{ span(n) }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
        <input class="chip chipin" [attr.aria-label]="t('composer.where', 'Where')" [placeholder]="t('composer.where', 'Where')" [value]="d.where()" #wh (input)="d.where.set(wh.value)" />
        @if (hosting.hasValue()) {<button type="button" class="chip zoomc" [class.on]="d.zoom()" [attr.aria-pressed]="d.zoom()" (click)="d.zoom.set(!d.zoom())"><app-i m="meeting" [s]="14" />{{ t('composer.zoom', 'Zoom link') }}</button>}
        @for (g of d.asked(); track g.key) {<span class="chip"><app-face [name]="g.name" size="sm" />{{ g.name }}<button type="button" class="ml-x" [attr.aria-label]="t('composer.take_off', 'Take {name} off', { name: g.name })" (click)="unask(g.key)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
        @if (askable().length) {
          <label class="chip pickc"><app-i m="add" [s]="12" [b]="true" /><select [attr.aria-label]="t('composer.ask', 'Ask someone')" #c (change)="ask(c.value); c.value = ''"><option value="">{{ t('composer.ask', 'Ask someone') }}</option>@for (p of askable(); track p.key) {<option [value]="p.key">{{ p.name }}</option>}</select></label>
        }
      </div>
      @if (d.zoom() && hosting.hasValue()) {
        @let h = hosting.value();
        @if (!h.host) {<p class="cmpf-warn" role="note"><app-i m="late" [s]="14" [b]="true" />{{ h.why }}</p>
          @if (h.only) {<div class="cmpf-row"><button type="button" class="btn sm" (click)="hostAs(h.only)">{{ t('zoom.host_as', 'Host as {email}', { email: h.only }) }}</button></div>}}
        @else if (h.longest && d.length() > h.longest) {<p class="cmpf-warn" role="note"><app-i m="late" [s]="14" [b]="true" />{{ t('composer.zoom_longest', 'Zoom’s Basic plan ends a meeting after {n, plural, one {# minute} other {# minutes}}.', { n: h.longest }) }}</p>}
      }
      @if (!d.byHand()) {<button beside type="button" class="btn quiet sm" (click)="d.byHand.set(true)">{{ t('record.booking_other', 'Another time') }}</button>}
    </app-writing>
  `,
})
export class Eventing {
  readonly kind = input.required<Sold>();
  readonly sheet = input(false);
  private readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly span = span;
  protected readonly draft = computed(() => this.kind().talk.drafts);
  protected readonly hosting = resource({ loader: () => this.mail.zoomHost() });
  protected readonly guests = computed(() => this.draft().asked().filter(g => g.key.startsWith('u')).map(g => +g.key.slice(1)));
  protected readonly askable = computed(() => [
    ...this.kind().people().map(p => ({ key: 'p' + p.id, name: p.name })),
    ...(this.api.cat()?.alone ? [] : [...this.api.people()].filter(([id]) => id !== this.api.me()?.id).map(([id, name]) => ({ key: 'u' + id, name }))),
  ].filter(p => !this.draft().asked().some(g => g.key === p.key)));

  protected ask(key: string) {
    const who = this.askable().find(p => p.key === key);
    if (who) this.draft().asked.update(all => [...all, who]);
  }
  protected unask(key: string) { this.draft().asked.update(all => all.filter(g => g.key !== key)); }

  protected async hostAs(email: string) {
    try {
      await this.mail.linkZoom(this.api.me()!.id, email);
      this.hosting.reload();
      this.toasts.show(t('zoom.linked_you', 'Your meetings are hosted as {email} now', { email }));
    } catch (e) { this.kind().talk.refused(e); }
  }

  protected readonly send = async (): Promise<Record<string, string> | void> => {
    const { page, talk } = this.kind(), d = this.draft(), subject = d.subject().trim();
    if (!subject) return { subject: t('composer.say_happening', 'Say what is happening.') };
    const from = new Date(!d.byHand() && d.when() ? d.when() : d.start()), people = d.asked().filter(g => g.key.startsWith('p')).map(g => +g.key.slice(1));
    const made = await this.api.create('event', { subject, start_at: iso(from), end_at: iso(new Date(from.getTime() + d.length() * 60_000)), location: d.where().trim() || null, ...this.kind().subject() });
    if (d.asked().length) await this.mail.invite(made['id'], this.guests(), people);
    const why = this.hosting.hasValue() && d.zoom() ? await this.mail.zoom(made['id']).then(() => '', e => refusal(e).lines.map(l => l.text).join(' ')) : '', when = dayTime(made['start_at']);
    this.toasts.show(why ? t('composer.no_zoom', 'Booked for {when}, with no Zoom link: {why}', { when, why }) : t('composer.booked', 'Booked for {when}', { when }), { undo: async () => { await this.api.remove('event', made['id']); page.wrote(); } });
    talk.clear();
  };
}
