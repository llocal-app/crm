import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, afterRenderEffect, computed, effect, inject, input, model, output, resource, signal, untracked, viewChild } from '@angular/core';
import { Api, Rec, refusal } from '../api';
import { RecordApi } from '../record/api';
import { SalesApi } from '../../sales-api';
import { t } from '../i18n';
import { MailApi } from '../../mail-api';
import { Toasts, quote } from '../../ui';
import { Day } from '../form/day';
import { dayTime, isoDay, today } from '../format';
import { FreeTimes } from '../../crm/free';
import { MailComposer } from '../../crm/mail';
import { Face, Glyph, Key, Meaning, TaskMark } from '../marks/marks';

export type Kind = '' | 'note' | 'mail' | 'call' | 'task' | 'event';
const outcomes = ['Reached', 'No answer', 'Left a message'];
const others: [Kind, string, Meaning, () => string][] = [['mail', 'Write an email', 'mail', () => t('composer.k_mail', 'Email')], ['call', 'Log a call', 'call', () => t('composer.k_call', 'Call')],
  ['task', 'Add a task', 'task', () => t('composer.k_task', 'Task')], ['event', 'Add an event', 'event', () => t('composer.k_event', 'Event')]];
const types: [string, Meaning][] = [['Call', 'call'], ['Email', 'mail'], ['Meeting', 'meeting'], ['Other', 'task']];
const day = (n: number) => today(n);
const pad = (n: number) => String(n).padStart(2, '0');
/** The next whole hour, as a datetime-local field holds it. */
const soon = () => { const d = new Date(Date.now() + 3_600_000); return `${isoDay(d)}T${pad(d.getHours())}:00`; };

/**
 * One quiet line, "Write a note", with the other kinds as glyphs at its end. It opens where
 * it stands into a note, a logged call (how it went, and a follow-up task in the same act),
 * a task or an event. @ names a colleague; a file is dropped on it or picked; ⌘↵ saves and
 * Escape puts it away. While it is open its button is the filled one.
 *
 *   <app-composer object="opportunity" [id]="39" [people]="contacts" [(kind)]="writing" (done)="reload()" />
 */
@Component({
  selector: 'app-composer',
  imports: [Day, Face, FreeTimes, Glyph, Key, MailComposer, NgTemplateOutlet, TaskMark],
  template: `
    @if (!kind()) {
      <div class="cmp" [class.over]="over()" (dragover)="drag($event)" (dragleave)="over.set(false)" (drop)="drop($event)">
        <input class="cmp-in" [placeholder]="internal() ? 'Write an internal note' : 'Write a note'" [attr.aria-label]="internal() ? 'Write an internal note' : 'Write a note'" (focus)="kind.set('note')" />
        <button type="button" class="kd" aria-label="Attach a file" title="Attach a file" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>
        @for (k of others; track k[0]) {<button type="button" class="kd worded" [attr.aria-label]="k[1]" [title]="k[1]" (click)="kind.set(k[0])"><app-i [m]="k[2]" [s]="18" /><span>{{ k[3]() }}</span></button>}
      </div>
    } @else if (kind() === 'mail') {
      <div class="cmpf cmpf-mail">
        @if (sheet()) {<ng-container *ngTemplateOutlet="kindsT" />}
        <app-mail [object]="object()" [id]="id()" [people]="people()" (done)="kind.set(''); done.emit()" (closed)="kind.set('')" (filed)="filed.emit()" />
      </div>
    } @else {
      <form class="cmpf" #form [class.over]="over()" [attr.aria-label]="label()" (submit)="$event.preventDefault(); send()" (keydown.meta.enter)="send()" (keydown.control.enter)="send()" (keydown.escape)="escape($event)"
        (dragover)="drag($event)" (dragleave)="over.set(false)" (drop)="drop($event)">
        @if (sheet()) {<ng-container *ngTemplateOutlet="kindsT" />}
        @if (errors()['']; as e) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>}
        @switch (kind()) {
          @case ('call') {
            <div class="cmpf-h"><app-i m="call" [s]="18" /><span>Call</span>
              @if (people().length) {
                <span>with</span>
                <label class="chip pickc"><app-face [name]="whoName()" size="sm" /><select aria-label="Who it was with" #w (change)="who.set(+w.value)">@for (p of people(); track p.id) {<option [value]="p.id" [selected]="p.id === who()">{{ p.name }}</option>}<option value="0" [selected]="!who()">Someone else</option></select><app-i m="opens" [s]="12" [b]="true" /></label>
              }
              <span class="grow"></span>
              <label class="mins"><input inputmode="numeric" aria-label="Minutes it took" placeholder="0" [value]="minutes()" #m (input)="minutes.set(m.value)" />m</label>
            </div>
            <div class="seg" role="radiogroup" aria-label="How it went">
              @for (o of outcomes; track o) {<button type="button" role="radio" [class.on]="outcome() === o" [attr.aria-checked]="outcome() === o" (click)="outcome.set(o)">{{ o }}</button>}
            </div>
            <!-- The open call task with this person is ticked by the call that makes it: unticked, it stays open. -->
            @if (dueCall(); as d) {<button type="button" class="cl-done" [attr.aria-pressed]="closing()" (click)="kept.set(closing() ? d['id'] : undefined)"><app-task [done]="closing()" /><span>{{ t('composer.call_done', 'Done: {task}', { task: d['subject'] }) }}</span></button>}
          }
          @case ('task') {
            <div class="cmpf-h"><app-task /><input class="cmpf-s" data-first aria-label="Task" placeholder="What is to be done" [value]="subject()" #s (input)="subject.set(s.value)" [class.invalid]="!!errors()['subject']" /></div>
            @if (errors()['subject']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
            <div class="cmpf-row">
              <span class="seg" role="radiogroup" aria-label="Kind of task">
                @for (t of types; track t[0]) {<button type="button" role="radio" [class.on]="type() === t[0]" [attr.aria-checked]="type() === t[0]" [attr.aria-label]="t[0]" [title]="t[0]" (click)="type.set(t[0])"><app-i [m]="t[1]" [s]="16" /></button>}
              </span>
              <app-day class="chip pickc" label="Due" [value]="due()" (changed)="due.set($event ?? '')" />
              @if (!api.cat()?.alone) {
                <label class="chip pickc"><app-face [name]="api.people().get(owner())" size="sm" /><select aria-label="Assigned to" #o (change)="owner.set(+o.value)">@for (p of api.people(); track p[0]) {<option [value]="p[0]" [selected]="p[0] === owner()">{{ p[1] }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              }
            </div>
          }
          @case ('event') {
            <div class="cmpf-h"><app-i m="event" [s]="18" /><input class="cmpf-s" data-first aria-label="Event" placeholder="What is happening" [value]="subject()" #s (input)="subject.set(s.value)" [class.invalid]="!!errors()['subject']" /></div>
            @if (errors()['subject']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
            @if (byHand()) {
              <div class="cmpf-row"><label class="chip pickc"><input type="datetime-local" aria-label="Starts" [value]="start()" #st (change)="start.set(st.value)" /></label><button type="button" class="btn quiet sm" (click)="byHand.set(false)">Free times</button></div>
            } @else {
              <app-free [minutes]="length()" [colleagues]="guests()" [value]="when()" (picked)="when.set($event)" />
            }
            <div class="cmpf-row">
              <label class="chip pickc"><select aria-label="How long" #l (change)="length.set(+l.value)">@for (n of [15, 30, 45, 60, 90, 120]; track n) {<option [value]="n" [selected]="n === length()">{{ n < 60 ? n + 'm' : n % 60 ? '1h 30m' : n / 60 + 'h' }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              <input class="chip chipin" aria-label="Where" placeholder="Where" [value]="where()" #wh (input)="where.set(wh.value)" />
              @if (zoomable()) {<button type="button" class="chip zoomc" [class.on]="zoom()" [attr.aria-pressed]="zoom()" (click)="zoom.set(!zoom())"><app-i m="meeting" [s]="14" />{{ t('composer.zoom', 'Zoom link') }}</button>}
              @for (g of asked(); track g.key) {<span class="chip"><app-face [name]="g.name" size="sm" />{{ g.name }}<button type="button" class="ml-x" [attr.aria-label]="'Take ' + g.name + ' off'" (click)="unask(g.key)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
              @if (askable().length) {
                <label class="chip pickc"><app-i m="add" [s]="12" [b]="true" /><select aria-label="Ask someone" #c (change)="ask(c.value); c.value = ''"><option value="">Ask someone</option>@for (p of askable(); track p.key) {<option [value]="p.key">{{ p.name }}</option>}</select></label>
              }
            </div>
            @if (zoom() && hosting.hasValue()) {
              @let h = hosting.value();
              @if (!h.host) {<p class="cmpf-warn" role="note"><app-i m="late" [s]="14" [b]="true" />{{ h.why }}</p>
                @if (h.only) {<div class="cmpf-row"><button type="button" class="btn sm" (click)="hostAs(h.only)">{{ t('zoom.host_as', 'Host as {email}', { email: h.only }) }}</button></div>}}
              @else if (h.longest && length() > h.longest) {<p class="cmpf-warn" role="note"><app-i m="late" [s]="14" [b]="true" />{{ t('composer.zoom_longest', 'Zoom’s Basic plan ends a meeting after {n, plural, one {# minute} other {# minutes}}.', { n: h.longest }) }}</p>}
            }
          }
        }
        @if (kind() === 'note' || kind() === 'call') {
          <div class="cmpf-w">
            <textarea class="cmpf-box" data-first rows="3" #box [attr.aria-label]="kind() === 'call' ? 'What was said' : internal() ? 'Internal note' : 'Note'" [placeholder]="kind() === 'call' ? 'What was said' : internal() ? 'Only your team sees this' : 'Write a note. @ names a colleague'"
              [value]="body()" [class.invalid]="!!errors()['body'] || !!errors()['mentions']" (input)="typed(box)" (keydown)="key($event, box)" (blur)="asking.set(undefined)"></textarea>
            @if (matches().length) {
              <div class="pop atpop" role="listbox" aria-label="Colleagues">
                @for (p of matches(); track p.id; let i = $index) {
                  <button type="button" class="opt" role="option" [class.on]="i === at()" [attr.aria-selected]="i === at()" (pointerdown)="$event.preventDefault()" (click)="mention(p, box)"><app-face [name]="p.name" size="sm" /><span><span class="t">{{ p.name }}</span></span>@if (i === at()) {<app-key>↵</app-key>}</button>
                }
              </div>
            }
          </div>
          @if (errors()['body'] || errors()['mentions']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
        }
        @if (kind() === 'call') {
          <div class="then"><app-task /><input class="chip chipin grow" aria-label="Follow-up task" placeholder="Follow up" [value]="then()" #t (input)="then.set(t.value); follow.set(!!t.value.trim())" />
            <app-day class="chip pickc" label="Follow-up due" [value]="due()" (changed)="due.set($event ?? '')" />
            <label class="swl">Add this task<button type="button" role="switch" class="sw" [class.on]="follow()" [attr.aria-checked]="follow()" aria-label="Add this task" (click)="follow.set(!follow())"></button></label>
          </div>
        }
        <div class="cmpf-f">
          <button type="button" class="btn quiet sm" (click)="cancel()">Cancel</button>
          @if (kind() === 'event' && !byHand()) {<button type="button" class="btn quiet sm" (click)="byHand.set(true)">Another time</button>}
          @if (kind() === 'note' || kind() === 'call') {<button type="button" class="btn quiet sm icon" aria-label="Attach a file" title="Attach a file" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>}
          <span class="grow"></span>
          <button class="btn primary" [disabled]="busy()">{{ label() }}<app-key>⌘↵</app-key></button>
        </div>
      </form>
    }
    <input type="file" hidden multiple #pick aria-label="Files to attach" (change)="add(pick.files); pick.value = ''" />
    <ng-template #kindsT>
      <div class="seg cmpf-k" role="radiogroup" aria-label="What to write">
        <button type="button" role="radio" [class.on]="kind() === 'note'" [attr.aria-checked]="kind() === 'note'" aria-label="Write a note" (click)="kind.set('note')"><app-i m="note" [s]="18" /><span>{{ t('composer.k_note', 'Note') }}</span></button>
        @for (k of others; track k[0]) {<button type="button" role="radio" [class.on]="kind() === k[0]" [attr.aria-checked]="kind() === k[0]" [attr.aria-label]="k[1]" (click)="kind.set(k[0])"><app-i [m]="k[2]" [s]="18" /><span>{{ k[3]() }}</span></button>}
      </div>
    </ng-template>
  `,
})
export class Composer {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  /** The leads and contacts a call may have been with: the record's own people. */
  readonly people = input<{ id: number; name: string }[]>([]);
  /** The record's open tasks: a call logged with the person one of them is a call to closes it, unless it is unticked. */
  readonly open = input<Rec[]>([]);
  protected readonly dueCall = computed(() => this.open().find(x => x['kind'] === 'task' && x['type'] === 'Call' && x['who_id'] != null && x['who_id'] === this.who() && !x['completed_at']));
  /** The task left open by an untick. */
  protected readonly kept = signal<number | undefined>(undefined);
  protected readonly closing = computed(() => !!this.dueCall() && this.kept() !== this.dueCall()!['id']);
  /** A case's notes are internal: customers never see them. */
  readonly internal = input(false);
  /** In a phone's sheet: always open, with the kinds to switch between. */
  readonly sheet = input(false);
  readonly kind = model<Kind>('');
  /** Something was written: a note, a call, a task or an event. */
  readonly done = output();
  /** A file was added to the record, or taken off again. */
  readonly filed = output();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly sales = inject(SalesApi);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  private readonly form = viewChild<ElementRef<HTMLFormElement>>('form');
  protected readonly outcomes = outcomes;
  protected readonly others = others;
  protected readonly t = t;
  protected readonly types = types;

  protected readonly body = signal('');
  protected readonly who = signal(0);
  protected readonly outcome = signal(outcomes[0]);
  protected readonly minutes = signal('');
  protected readonly then = signal('');
  protected readonly follow = signal(false);
  protected readonly due = signal(day(1));
  protected readonly subject = signal('');
  protected readonly type = signal('Call');
  protected readonly owner = signal(0);
  protected readonly start = signal(soon());
  /** The free time picked for an event; by hand, its start is typed instead. */
  protected readonly when = signal('');
  protected readonly byHand = signal(false);
  /** Who is asked to an event: the record's people, and colleagues, whose free time decides which times are offered. */
  protected readonly asked = signal<{ key: string; name: string }[]>([]);
  protected readonly guests = computed(() => this.asked().filter(g => g.key.startsWith('u')).map(g => +g.key.slice(1)));
  protected readonly askable = computed(() => [
    ...this.people().map(p => ({ key: 'p' + p.id, name: p.name })),
    ...(this.api.cat()?.alone ? [] : [...this.api.people()].filter(([id]) => id !== this.api.me()?.id).map(([id, name]) => ({ key: 'u' + id, name }))),
  ].filter(p => !this.asked().some(g => g.key === p.key)));
  protected readonly length = signal(30);
  protected readonly where = signal('');
  /** What the company's Zoom does for the person, asked once an event is being written: none while Zoom isn't connected. */
  protected readonly hosting = resource({
    params: () => (this.kind() === 'event' ? true : undefined),
    loader: () => this.mail.zoomHost(),
  });
  protected readonly zoomable = computed(() => this.hosting.hasValue());
  /** The event gets a Zoom meeting, hosted by whoever makes it. */
  protected readonly zoom = signal(false);
  /** An Admin Zoom can't host for, on an account of one user: their meetings hosted as that user, in one press. */
  protected async hostAs(email: string) {
    try {
      await this.mail.linkZoom(this.api.me()!.id, email);
      this.hosting.reload();
      this.toasts.show(t('zoom.linked_you', 'Your meetings are hosted as {email} now', { email }));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected readonly busy = signal(false);
  protected readonly over = signal(false);
  protected readonly errors = signal<Record<string, string>>({});
  /** What is typed after an @, while a colleague is being named. */
  protected readonly asking = signal<string | undefined>(undefined);
  protected readonly at = signal(0);
  private readonly named = new Map<number, string>();

  protected readonly label = computed(() => ({ '': '', mail: 'Send', note: this.internal() ? 'Add internal note' : 'Add note', call: 'Log call', task: 'Add task', event: 'Add event' })[this.kind()]);
  protected ask(key: string) {
    const who = this.askable().find(p => p.key === key);
    if (who) this.asked.update(all => [...all, who]);
  }
  protected unask(key: string) { this.asked.update(all => all.filter(g => g.key !== key)); }
  protected readonly whoName = computed(() => this.people().find(p => p.id === this.who())?.name ?? null);
  /** Whom @ may name: the colleagues who may read the record. */
  private readonly readers = resource({
    params: () => (this.kind() === 'note' || this.kind() === 'call' ? { object: this.object(), id: this.id() } : undefined),
    loader: ({ params }) => this.records.readers(params.object, params.id),
  });
  protected readonly matches = computed(() => {
    const q = this.asking(), me = this.api.me()?.id;
    if (q === undefined || !this.readers.hasValue()) return [];
    return this.readers.value().filter(p => p.reads && p.id !== me && (p.name.toLowerCase().startsWith(q) || p.name.toLowerCase().split(' ').some(w => w.startsWith(q)))).slice(0, 5);
  });

  constructor() {
    effect(() => {
      const first = this.people()[0]?.id ?? 0, me = this.api.me()?.id ?? 0;
      untracked(() => { this.who.set(first); this.owner.set(me); });
    });
    // Opening puts the caret where the writing starts, as soon as it is drawn.
    afterRenderEffect(() => {
      if (this.kind()) this.form()?.nativeElement.querySelector<HTMLElement>('[data-first]')?.focus();
    });
  }

  protected typed(box: HTMLTextAreaElement) {
    this.body.set(box.value);
    const m = /(?:^|\s)@([\p{L}'-]*(?: [\p{L}'-]*)?)$/u.exec(box.value.slice(0, box.selectionStart));
    this.asking.set(m ? m[1].toLowerCase() : undefined);
    this.at.set(0);
  }

  protected key(e: KeyboardEvent, box: HTMLTextAreaElement) {
    const found = this.matches();
    if (!found.length) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      this.at.update(i => (i + (e.key === 'ArrowDown' ? 1 : found.length - 1)) % found.length);
    } else if ((e.key === 'Enter' && !e.metaKey && !e.ctrlKey) || e.key === 'Tab') {
      e.preventDefault();
      this.mention(found[this.at()], box);
    } else if (e.key === 'Escape') {
      e.stopPropagation();
      e.preventDefault();
      this.asking.set(undefined);
    }
  }

  protected mention(p: { id: number; name: string }, box: HTMLTextAreaElement) {
    const upTo = box.value.slice(0, box.selectionStart), from = upTo.lastIndexOf('@');
    const text = `${upTo.slice(0, from)}@${p.name} `;
    box.value = text + box.value.slice(box.selectionStart);
    box.setSelectionRange(text.length, text.length);
    this.named.set(p.id, p.name);
    this.body.set(box.value);
    this.asking.set(undefined);
    box.focus();
  }

  protected escape(e: Event) {
    e.stopPropagation();
    this.cancel();
  }

  protected cancel() {
    this.errors.set({});
    this.kind.set('');
  }

  protected drag(e: DragEvent) {
    if (!e.dataTransfer?.types.includes('Files')) return;
    e.preventDefault();
    this.over.set(true);
  }

  protected drop(e: DragEvent) {
    e.preventDefault();
    this.over.set(false);
    this.add(e.dataTransfer?.files ?? null);
  }

  /** A file goes on the record at once, and can be taken off again from the toast. */
  protected async add(files: FileList | null) {
    for (const file of Array.from(files ?? [])) {
      try {
        const got = await this.records.addFile(this.object(), this.id(), file);
        this.toasts.show(`Added ${quote(got.name)}`, { undo: async () => { await this.records.removeFile(got.id); this.filed.emit(); } });
        this.filed.emit();
      } catch (e) {
        this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      }
    }
  }

  protected async send() {
    if (this.busy()) return;
    const object = this.object(), id = this.id(), body = this.body().trim(), subject = this.subject().trim();
    const person = ['lead', 'contact'].includes(object), about = person ? { who_id: id } : { what_id: id };
    const mentions = [...this.named].filter(([, name]) => body.includes('@' + name)).map(([n]) => n);
    if ((this.kind() === 'task' || this.kind() === 'event') && !subject) return this.errors.set({ subject: this.kind() === 'task' ? 'Say what is to be done.' : 'Say what is happening.' });
    this.busy.set(true);
    this.errors.set({});
    try {
      if (this.kind() === 'note') {
        await this.records.log(object, id, { kind: 'note', body, mentions });
      } else if (this.kind() === 'call') {
        const who = this.people().find(p => p.id === this.who()), minutes = parseInt(this.minutes(), 10);
        await this.records.log(object, id, {
          kind: 'call', body, mentions, subject: who?.name ?? '', who: who ? [who.id] : [], outcome: this.outcome(), ...(minutes > 0 ? { duration_seconds: minutes * 60 } : {}),
          ...(this.follow() && this.then().trim() ? { task: { subject: this.then().trim(), due_date: this.due() || null } } : {}),
        });
        if (this.closing()) await this.sales.complete(this.dueCall()!['id']);
      } else if (this.kind() === 'task') {
        await this.sales.addTask({ subject, type: this.type(), due_date: this.due() || null, ...about, ...(this.owner() ? { owner_id: this.owner() } : {}) });
      } else {
        // The free time picked; typed by hand, or before the free times are read, the start in its field.
        const from = new Date(!this.byHand() && this.when() ? this.when() : this.start()), people = this.asked().filter(g => g.key.startsWith('p')).map(g => +g.key.slice(1));
        const made = await this.api.create('event', { subject, start_at: from.toISOString().slice(0, 19) + 'Z', end_at: new Date(from.getTime() + this.length() * 60_000).toISOString().slice(0, 19) + 'Z', location: this.where().trim() || null, ...about });
        if (this.asked().length) await this.mail.invite(made['id'], this.guests(), people);
        // The event stands without its link when Zoom can't host it, and the toast says why.
        const why = this.zoomable() && this.zoom() ? await this.mail.zoom(made['id']).then(() => '', e => refusal(e).lines.map(l => l.text).join(' ')) : '';
        this.toasts.show(why ? t('composer.no_zoom', 'Booked for {when}, with no Zoom link: {why}', { when: dayTime(made['start_at']), why }) : `Booked for ${dayTime(made['start_at'])}`,
          { undo: async () => { await this.api.remove('event', made['id']); this.done.emit(); } });
      }
      this.body.set(''); this.subject.set(''); this.then.set(''); this.follow.set(false); this.minutes.set(''); this.where.set(''); this.named.clear(); this.asked.set([]); this.when.set(''); this.zoom.set(false);
      this.kind.set('');
      this.done.emit();
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const key = ['body', 'mentions', 'subject'].includes(line.field) ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
    } finally {
      this.busy.set(false);
    }
  }
}
