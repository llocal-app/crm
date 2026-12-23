import { HttpClient } from '@angular/common/http';
import { Component, ViewEncapsulation, computed, effect, inject, signal, untracked } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { namesLike } from './base/names';
import { Dialog } from './base/form/form';
import { dayTime, list, minuteOf, since, weekdayName } from './base/format';
import { plural } from './plural';
import { Face, Glyph, Info, Meaning, Share, Tile } from './base/marks/marks';
import { RunDot, RunMark } from './base/marks/marks-setup';
import { State } from './base/marks/state';
import { Connections, Enrolee, Enrolled, MailApi, Sequence, Step, Template } from './mail-api';
import { Toasts } from './ui';
import { t } from './base/i18n';

type Editing = Pick<Sequence, 'name' | 'send_days' | 'from_minute' | 'to_minute' | 'is_active' | 'steps'> & { id?: number };
const most = 250;
const week = [1, 2, 3, 4, 5, 6, 0];
/** What ends a sequence for a person, each with its glyph and its word once it has. */
const stops: [string, Meaning, string, string][] = [['replied', 'reply', 'Reply', 'Replied'], ['bounced', 'undo', 'Bounce', 'Bounced'], ['booked', 'event', 'Booking', 'Booked a meeting'], ['unsubscribed', 'blocks', 'Unsubscribe', 'Unsubscribed']];
const waitWords = (days: number) => (days === 0 ? 'At once' : days === 1 ? '1 day later' : `${days} days later`);

/**
 * Sequences: a few mails and tasks sent for a person one after another, from their own
 * mailbox, until the customer answers. A sequence is drawn as what it is: a short path, its
 * waits as lengths, and on each step what came of it. Its limits are on the page as pictures:
 * the days and hours it sends in, the day's number, and the four things that stop it.
 */
@Component({
  selector: 'app-sequences',
  styleUrls: ['./crm/mail.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Face, Glyph, Info, NgTemplateOutlet, RouterLink, RunMark, Share, State, Tile],
  template: `
    <header class="mp-head">
      @if (open()) {<a class="btn quiet sm icon" routerLink="/sequences" aria-label="All sequences"><app-i m="back" [s]="18" /></a>}
      @if (open(); as s) {<input class="mp-name" aria-label="Name" placeholder="Name this sequence" maxlength="120" [value]="s.name" #n [class.invalid]="!!errors()['name']" (input)="set({ name: n.value })" />}
      @else {<h1>Sequences</h1>}
      @if (!open()) {<app-info text="A sequence sends a few mails and tasks, one after another, from your own mailbox, to people you would write to yourself. It stops for a person the moment they reply, bounce, book a meeting or unsubscribe." />}
      @if (!open()) {<span class="grow"></span>}
      @if (!open() && list()?.length) {<button type="button" class="btn" (click)="start()"><app-i m="add" [s]="18" />New sequence</button>}
      @if (open(); as s) {
        <label class="swl">{{ s.is_active ? 'On' : 'Off' }}<input type="checkbox" role="switch" class="swi" aria-label="On" [checked]="s.is_active" (change)="set({ is_active: $any($event.target).checked })" /></label>
        @if (s.id) {<button type="button" class="btn" [class.primary]="!dirty() && !picking()" (click)="pick()"><app-i m="add" [s]="18" />Add people</button>}
        @if (dirty() || !s.id) {<button type="button" class="btn primary" [disabled]="busy()" (click)="save()">Save</button>}
      }
    </header>
    @if (failed(); as text) {
      <div class="card"><app-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></app-state></div>
    } @else if (!list()) {
      <div class="card mp-bone" role="status" aria-label="Loading">@for (w of [40, 64, 52]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
    } @else if (open(); as s) {
      <section class="card sq-card" aria-label="Steps">
        @if (errors()['name'] || errors()['']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
        <ol class="sq-path" aria-label="The path">
          <li class="sq-start"><span class="sq-node dot" aria-hidden="true"></span><span class="sq-cap"><b>Enrolled</b></span></li>
          @for (st of s.steps; track $index; let i = $index) {
            <li class="sq-step" [style.--days]="lengthOf(st.wait_days)">
              <span class="sq-wait"><span class="sq-days">{{ st.wait_days ? st.wait_days + 'd' : '' }}</span></span>
              <button type="button" class="sq-node" [class.on]="sel() === i && (!phone() || stepping())" [attr.aria-pressed]="sel() === i && (!phone() || stepping())" [attr.aria-label]="'Step ' + (i + 1) + ': ' + title(st) + ', ' + waitWords(st.wait_days)" (click)="sel.set(i); stepping.set(phone())"><app-i [m]="glyph(st)" [s]="18" /></button>
              <span class="sq-cap"><b>{{ title(st) }}</b>
                @if (st.sent || st.waiting) {
                  @if (st.sent) {<span class="meta">{{ st.kind === 'task' ? t('sequences.made', '{n, plural, one {# made} other {# made}}', { n: st.sent }) : t('sequences.sent', '{n, plural, one {# sent} other {# sent}}', { n: st.sent }) }}</span>}
                  @if (st.practice) {<span class="sq-prac" [title]="t('sequences.practice_why', 'Sent from a practice mailbox: kept on each record, delivered to nobody')"><span class="chip ml-prac">{{ t('mail.practice', 'Practice') }}</span>{{ t('sequences.to_nobody', '{n, plural, one {# to nobody} other {# to nobody}}', { n: st.practice }) }}</span>}
                  @if (st.waiting) {<span class="meta">{{ t('sequences.waiting', '{n, plural, one {# about to go} other {# about to go}}', { n: st.waiting }) }}</span>}
                  @if (st.replied) {<span class="sq-good">{{ st.replied }} replied</span>}@if (st.booked) {<span class="sq-good">{{ st.booked }} booked</span>}
                }
              </span>
            </li>
          }
          @if (s.steps.length < 20) {<li class="sq-step sq-more" [style.--days]="1"><span class="sq-wait"></span><button type="button" class="sq-node add" aria-label="Add a step" title="Add a step" (click)="addStep()"><app-i m="add" [s]="18" /></button></li>}
        </ol>
        @if (!phone()) {<ng-container *ngTemplateOutlet="edit" />}
      </section>

      <div class="sq-lims">
        <section class="card sq-lim" aria-label="When it sends">
          <h2>Sends<span class="meta" title="Each person’s mail goes in the time zone of whoever enrolled them">in the sender’s time</span></h2>
          <div class="sq-week" role="group" aria-label="Sending days">@for (d of week; track d) {<button type="button" [class.on]="s.send_days.includes('' + d)" [attr.aria-pressed]="s.send_days.includes('' + d)" (click)="day(d)">{{ weekdayName(d) }}</button>}</div>
          <div class="sq-hours" role="img" [attr.aria-label]="s.from_minute === 0 && s.to_minute === 1440 ? 'All day' : minuteOf(s.from_minute) + ' to ' + (s.to_minute === 1440 ? 'Midnight' : minuteOf(s.to_minute))" [style.--from]="s.from_minute / 14.4" [style.--to]="s.to_minute / 14.4"><i></i></div>
          @if (s.from_minute === 0 && s.to_minute === 1440) {
            <div class="sq-row"><b class="sq-allday">All day</b><button type="button" class="btn sm" (click)="set(hoursOf())">Set hours</button></div>
          } @else {
          <div class="sq-row">
            <label class="chip pickc"><select aria-label="From" #hf (change)="set({ from_minute: +hf.value })">@for (h of hours.slice(0, 24); track h) {<option [value]="h" [selected]="h === s.from_minute" [disabled]="h >= s.to_minute">{{ minuteOf(h) }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
            <app-i m="then" [s]="12" [b]="true" />
            <label class="chip pickc"><select aria-label="To" #ht (change)="set({ to_minute: +ht.value })">@for (h of hours.slice(1); track h) {<option [value]="h" [selected]="h === s.to_minute" [disabled]="h <= s.from_minute">{{ h === 1440 ? 'Midnight' : minuteOf(h) }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
            @if (s.from_minute > 0 || s.to_minute < 1440) {<button type="button" class="btn quiet sm" (click)="set({ from_minute: 0, to_minute: 1440 })">All day</button>}
          </div>
          }
        </section>
        <section class="card sq-lim" aria-label="A day’s number">
          <h2>A day<app-info text="Each mailbox sends this many sequence mails in a day, spaced a few minutes apart. What is over waits for the next sending day. An Admin sets the number in Connections." /></h2>
          @if (box(); as b) {
            <p class="sq-big"><b>{{ b.sent }}</b> of {{ b.limit }} today</p>
            <app-share [p]="b.p" />
            <p class="meta sq-from">From {{ b.address }}</p>
            @if (b.practice) {<p class="sq-prac"><span class="chip ml-prac">{{ t('mail.practice', 'Practice') }}</span>{{ t('mail.goes_nobody', 'goes to nobody') }}</p>}
          } @else if (conns()) {
            <p class="sq-big"><b>{{ conns()!.sequence_daily_limit }}</b> a day</p>
            <a class="btn sm" routerLink="/connections"><app-i m="mail" [s]="16" />Connect my mailbox</a>
          }
        </section>
        <section class="card sq-lim" aria-label="What stops it">
          <h2>Stops on<app-info text="Each of the four always stops it for a person, the moment it happens. The number is how many it has stopped." /></h2>
          <ul class="sq-stops">@for (x of stops; track x[0]) {<li [attr.aria-label]="x[2] + ': on, ' + stopped(x[0]) + ' stopped'" [class.hit]="stopped(x[0]) > 0"><span class="sq-on" aria-hidden="true"><app-i m="done" [s]="12" [b]="true" /></span><app-i [m]="x[1]" [s]="18" /><span>{{ x[2] }}</span><b>{{ stopped(x[0]) }}</b></li>}</ul>
        </section>
      </div>

      @if (s.id) {
        <section class="card sq-people" aria-label="People">
          <header class="sq-ph"><h2>People</h2>@if (people(); as p) {<span class="meta">{{ inNow(p) }} in it now</span>}</header>
          @if (!people()) {
            <div class="mp-bone" role="status" aria-label="Loading"><span class="skel" style="width:50%"></span></div>
          } @else if (!people()!.length) {
            <app-state m="people" line="Nobody is in it yet" [small]="true" [flat]="true"><button type="button" class="btn sm" (click)="pick()"><app-i m="add" [s]="16" />Add people</button></app-state>
          } @else {
            <ul class="sq-rows">
              <!-- What each dot of a row means, said once right over the dots: nobody has to hover or look across the page to read them. -->
              <li class="sq-keyrow" role="presentation"><span class="sq-key" [attr.aria-label]="t('sequences.key', 'Each dot is a step')">
                <span><app-run [dots]="['ok']" />{{ t('sequences.key_done', 'Done') }}</span><span><app-run [dots]="['now']" />{{ t('sequences.key_now', 'Next') }}</span><span><app-run [dots]="['stop']" />{{ t('sequences.key_stop', 'Stopped') }}</span><span><app-run [dots]="['']" />{{ t('sequences.key_ahead', 'Still to come') }}</span>
              </span></li>
              @for (p of people(); track p.id) {
                <li>
                  <app-face [name]="p.name" size="sm" /><a class="sq-who" [routerLink]="['/o', p.object, p.person_id]">{{ p.name }}</a>
                  <app-run [dots]="dots(p, s.steps.length)" [label]="p.steps_done + ' of ' + s.steps.length + ' steps done'" />
                  <span class="sq-where" [class.good]="p.stop_reason === 'replied' || (p.stop_reason === 'booked' && !p.meeting?.cancelled)">{{ where(p) }}</span>
                  @if (p.state === 'active' && (p.user_id === api.me()?.id || api.admin())) {<button type="button" class="btn quiet sm" [attr.aria-label]="'Stop for ' + p.name" (click)="stop(p)">Stop</button>} @else {<span class="sq-nostop"></span>}
                </li>
              }
            </ul>
            @if (hidden()) {<p class="meta sq-hid">{{ hiddenLine() }}</p>}
          }
        </section>
      }
    } @else if (!list()!.length) {
      <div class="card"><app-state m="send" line="A few mails and tasks, sent one after another until they answer"><button type="button" class="btn primary" (click)="start()"><app-i m="add" [s]="18" />New sequence</button></app-state></div>
    } @else {
      @if (asked().length) {
        <div class="card sq-ask" role="status"><span class="avs">@for (p of asked().slice(0, 5); track p['id']) {<app-face [name]="p['name']" size="sm" />}</span><span class="sq-askt"><b>{{ askedLine() }}</b><span class="meta">Pick the sequence</span></span><a class="btn quiet sm" routerLink="/sequences">Not now</a></div>
      }
      <ul class="sq-list">
        @for (s of list(); track s.id) {
          <li class="card sq-item" [class.calm]="!s.is_active">
            <a class="sq-name" [routerLink]="[]" [queryParams]="{ id: s.id }"><b>{{ s.name }}</b>@if (!s.is_active) {<span class="chip">Off</span>}</a>
            <ol class="sq-path mini" role="img" [attr.aria-label]="pathWords(s)">
              <li class="sq-start"><span class="sq-node dot"></span></li>
              @for (st of s.steps; track $index) {<li class="sq-step" [style.--days]="lengthOf(st.wait_days)"><span class="sq-wait"><span class="sq-days">{{ st.wait_days ? st.wait_days + 'd' : '' }}</span></span><span class="sq-node"><app-i [m]="glyph(st)" [s]="14" /></span></li>}
            </ol>
            <p class="sq-sum"><span><b>{{ s.active_enrolments }}</b> in it now</span><span [class.sq-good]="s.stopped['replied']">{{ s.stopped['replied'] ?? 0 }} replied</span><span [class.sq-good]="s.stopped['booked']">{{ s.stopped['booked'] ?? 0 }} booked</span></p>
            @if (asked().length) {
              @let inside = inIt(s);
              @if (inside.length === asked().length) {<span class="sq-in" role="note"><app-i m="done" [s]="14" [b]="true" />{{ inLine(s, inside) }}</span>}
              @else {<span class="sq-enrol">@if (inside.length) {<span class="meta">{{ someIn(inside.length) }}</span>}<button type="button" class="btn" [disabled]="!s.is_active || busy()" (click)="enrolIn(s, ids())">Enrol here</button></span>}
            }
            @else {<a class="btn quiet sm icon" [routerLink]="[]" [queryParams]="{ id: s.id }" [attr.aria-label]="'Open ' + s.name"><app-i m="go" [s]="16" [b]="true" /></a>}
          </li>
        }
      </ul>
    }

      <ng-template #edit>@if (open(); as s) {@if (s.steps[sel()]; as st) {
          <div class="sq-edit" role="group" [attr.aria-label]="'Step ' + (sel() + 1)">
            <span class="seg" role="radiogroup" aria-label="What it does">
              <button type="button" role="radio" [attr.aria-checked]="st.kind === 'mail'" [class.on]="st.kind === 'mail'" (click)="step({ kind: 'mail', task_subject: null, task_type: null })"><app-i m="mail" [s]="16" />Mail</button>
              <button type="button" role="radio" [attr.aria-checked]="st.kind === 'task' && st.task_type === 'Call'" [class.on]="st.kind === 'task' && st.task_type === 'Call'" [title]="t('sequences.call_why', 'A task to call them, on your list the day it is due')" (click)="step({ kind: 'task', email_template_id: null, task_subject: st.task_subject ?? '', task_type: 'Call' })"><app-i m="call" [s]="16" />{{ t('sequences.kind_call', 'Call') }}</button>
              <button type="button" role="radio" [attr.aria-checked]="st.kind === 'task' && st.task_type !== 'Call'" [class.on]="st.kind === 'task' && st.task_type !== 'Call'" (click)="step({ kind: 'task', email_template_id: null, task_subject: st.task_subject ?? '', task_type: null })"><app-i m="task" [s]="16" />Task</button>
            </span>
            <span class="sq-stepper" role="group" aria-label="How long it waits"><button type="button" aria-label="A day sooner" [disabled]="!st.wait_days" (click)="step({ wait_days: st.wait_days - 1 })">−</button><b>{{ waitWords(st.wait_days) }}</b><button type="button" aria-label="A day later" [disabled]="st.wait_days >= 90" (click)="step({ wait_days: st.wait_days + 1 })">+</button></span>
            @if (st.kind === 'mail') {
              <label class="chip pickc sq-tpl" [class.invalid]="!!errors()['steps.' + sel()]"><app-i m="saved" [s]="14" /><select aria-label="Template" #tp (change)="step({ email_template_id: +tp.value || null })"><option value="">Pick a template</option>@for (t of templates(); track t.id) {<option [value]="t.id" [selected]="t.id === st.email_template_id">{{ t.name }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
              <a class="btn sm" routerLink="/templates" [queryParams]="st.email_template_id ? { id: st.email_template_id } : { new: 1 }">{{ st.email_template_id ? 'Edit it' : 'Write one' }}</a>
              @if (sel() > 0) {<label class="swl">In the same thread<input type="checkbox" role="switch" class="swi" aria-label="In the same thread" [checked]="st.is_reply" (change)="step({ is_reply: $any($event.target).checked })" /></label>}
            } @else {
              <input class="chip chipin sq-task" aria-label="What is to be done" placeholder="What is to be done" maxlength="255" [value]="st.task_subject ?? ''" #ts [class.invalid]="!!errors()['steps.' + sel()]" (input)="step({ task_subject: ts.value })" />
            }
            <span class="grow"></span>
            @if (s.steps.length > 1) {<button type="button" class="btn quiet sm icon" aria-label="Take this step out" title="Take this step out" (click)="removeStep()"><app-i m="delete" [s]="16" /></button>}
          </div>
          @if (errors()['steps.' + sel()]; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
        }}</ng-template>
    @if (phone()) {
      <app-dialog [open]="stepping()" (closed)="stepping.set(false)">
        <h2 head>{{ open()?.steps?.[sel()] ? title(open()!.steps[sel()]) : '' }}</h2>
        <div class="dialog-body sq-sheet"><ng-container *ngTemplateOutlet="edit" /></div>
        <footer class="dialog-foot"><button type="button" class="btn primary" (click)="stepping.set(false)">Done</button></footer>
      </app-dialog>
    }
    <app-dialog [open]="picking()" (closed)="picking.set(false)">
      <h2 head>Add people</h2>
      <div class="dialog-body sq-pick">
        @if (result(); as r) {
          <app-state m="done" [line]="plural(r.enrolled, 'person', 'people') + ' enrolled'" [small]="true" [flat]="true" />
          @if (r.skipped.length) {<ul class="sq-skip" aria-label="Not enrolled">@for (x of r.skipped; track x.id) {<li><b>{{ nameOf(x.id) }}</b><span class="meta">{{ x.why }}</span></li>}</ul>}
        } @else if (picked().length > most) {
          <div class="sq-kind" role="status">
            <span class="sq-crowd" aria-hidden="true">@for (i of crowd; track i) {<i [class.kept]="i < kept()"></i>}</span>
            <h3>{{ most }} at a time</h3>
            <p>From your own mailbox, {{ picked().length }} at once reads as bulk mail and gets refused. For a crowd, use a newsletter tool.</p>
            <p class="meta">{{ pace() }}</p>
            <button type="button" class="btn quiet sm" (click)="picked.set([])">Pick fewer</button>
          </div>
        } @else {
          <div class="sq-find"><app-i m="search" [s]="16" /><input type="search" aria-label="Find a lead or a contact" placeholder="Find a lead or a contact" [value]="q()" #fq (input)="find(fq.value)" /></div>
          @if (found().length) {<div class="ml-list" role="listbox" aria-label="Found">@for (h of found(); track h.id) {<button type="button" class="opt" role="option" (click)="add(h)"><app-tile [object]="h.object" size="xs" /><span><span class="t">{{ h.name }}</span></span><app-i m="add" [s]="14" [b]="true" /></button>}</div>}
          <label class="chip pickc sq-view"><app-i m="bullets" [s]="14" /><select aria-label="Everyone in a list" #vw (change)="fromView(vw.value); vw.value = ''"><option value="">Everyone in a list</option>@for (v of views(); track v.key) {<option [value]="v.key">{{ v.label }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
          @if (picked().length) {<div class="sq-picked" aria-label="To enrol">@for (p of picked().slice(0, 12); track p['id']) {<span class="chip"><app-face [name]="p['name']" size="sm" />{{ p['name'] }}<button type="button" class="ml-x" [attr.aria-label]="'Take ' + p['name'] + ' off'" (click)="unpick(p['id'])"><app-i m="remove" [s]="12" [b]="true" /></button></span>}@if (picked().length > 12) {<span class="meta">and {{ picked().length - 12 }} more</span>}</div>}
          @if (said()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ said() }}@if (noBox()) {<a routerLink="/connections">Connect my mailbox</a>}</p>}
        }
      </div>
      <footer class="dialog-foot">
        @if (result()) {<button type="button" class="btn primary" (click)="picking.set(false)">Done</button>}
        @else if (picked().length > most) {<button type="button" class="btn primary" (click)="picked.set(picked().slice(0, most))">Keep the first {{ most }}</button>}
        @else {<button type="button" class="btn quiet" (click)="picking.set(false)">Cancel</button><button type="button" class="btn primary" [disabled]="!picked().length || busy()" (click)="enrolIn(open()!, pickedIds())">{{ picked().length ? 'Enrol ' + picked().length : 'Enrol' }}</button>}
      </footer>
    </app-dialog>
  `,
})
export class Sequences {
  protected readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  protected readonly week = week;
  protected readonly stops = stops;
  protected readonly most = most;
  protected readonly hours = Array.from({ length: 25 }, (_, h) => h * 60);
  protected readonly crowd = Array.from({ length: 60 }, (_, i) => i);
  protected readonly weekdayName = weekdayName;
  protected readonly minuteOf = minuteOf;
  protected readonly waitWords = waitWords;
  protected readonly plural = plural;
  protected readonly t = t;

  protected readonly list = signal<Sequence[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly open = signal<Editing | undefined>(undefined);
  private readonly saved = signal('');
  protected readonly sel = signal(0);
  /** On a phone a step is edited in a sheet over its path. */
  protected readonly phone = signal(this.api.browser && matchMedia('(max-width: 639.98px)').matches);
  protected readonly stepping = signal(false);
  protected readonly busy = signal(false);
  protected readonly errors = signal<Record<string, string>>({});
  protected readonly templates = signal<Template[]>([]);
  protected readonly conns = signal<Connections | undefined>(undefined);
  protected readonly people = signal<Enrolee[] | undefined>(undefined);
  protected readonly hidden = signal(0);
  /** The people a list or a record sent here to be enrolled. */
  protected readonly asked = signal<Rec[]>([]);
  protected readonly ids = computed(() => this.asked().map(p => p['id'] as number));
  protected readonly picking = signal(false);
  protected readonly picked = signal<Rec[]>([]);
  protected readonly pickedIds = computed(() => this.picked().map(p => p['id'] as number));
  protected readonly q = signal('');
  protected readonly found = signal<{ id: number; object: string; name: string }[]>([]);
  protected readonly result = signal<Enrolled | undefined>(undefined);
  protected readonly said = signal('');
  protected readonly noBox = signal(false);
  private finds = 0;

  protected readonly dirty = computed(() => !!this.open() && JSON.stringify(this.open()) !== this.saved());
  /** The person's own mailbox: how many sequence mails it has sent today, of how many. */
  protected readonly box = computed(() => {
    const c = this.conns(), b = c?.connections.filter(x => x.state === 'connected' && x.user_id === this.api.me()?.id).flatMap(x => x.mailboxes).find(m => m.kind === 'personal' && m.is_active);
    if (!c || !b) return undefined;
    const limit = b.daily_limit ?? c.sequence_daily_limit;
    const practice = c.connections.some(x => x.system === 'standin' && x.mailboxes.includes(b));
    return { address: b.address, practice, sent: b.sequence_sent_today, limit, p: Math.min(100, Math.round((b.sequence_sent_today / limit) * 100)) };
  });
  protected readonly views = computed(() => ['lead', 'contact'].flatMap(object => (this.api.object(object)?.views ?? []).map(v => ({ key: `${object}:${v.id}`, label: `${this.api.object(object)!.plural_label}: ${v.name}` }))));
  /** Whom the people in hand are, by name: their faces alone would read as letters. */
  protected readonly askedLine = computed(() => {
    const names = this.asked().map(p => String(p['name']));
    return names.length <= 3 ? t('sequences.enrol_names', 'Enrol {names}', { names: list(names) }) : t('sequences.enrol_more', 'Enrol {first}, {second} and {n, plural, one {# other} other {# others}}', { first: names[0], second: names[1], n: names.length - 2 });
  });
  /** Of the crowd's 60 marks, as many as the share of those picked who would be kept. */
  protected readonly kept = computed(() => Math.round((this.crowd.length * most) / this.picked().length));
  protected readonly hiddenLine = computed(() => `${plural(this.hidden(), 'more person', 'more people')} whose records aren’t yours to see`);
  /** How long the first of those kept take to go, at the mailbox's number a day. */
  protected readonly pace = computed(() => {
    const limit = this.box()?.limit ?? this.conns()?.sequence_daily_limit ?? most, days = Math.ceil(most / limit);
    return days > 1 ? `At ${limit} a day, the first ${most} take ${days} days to go out.` : `At ${limit} a day, the first ${most} go out in a day.`;
  });
  /** Of the people in hand, those in a sequence now. */
  protected inIt(s: Sequence) { return (s.among ?? []).filter(a => this.ids().includes(a.id)); }
  protected inLine(s: Sequence, inside: { id: number; steps_done: number }[]) {
    return inside.length === 1 ? `${this.asked()[0]['name']} is in it · step ${Math.min(inside[0].steps_done + 1, s.steps.length)} of ${s.steps.length}` : `All ${inside.length} are in it`;
  }
  protected someIn(n: number) { return n === 1 ? `1 of ${this.asked().length} is in it already` : `${n} of ${this.asked().length} are in it already`; }

  constructor() {
    this.load();
    this.mail.templates().then(t => this.templates.set(t.filter(x => ['', 'lead', 'contact'].includes(x.object))), () => undefined);
    this.mail.connections().then(c => this.conns.set(c), () => undefined);
    this.route.queryParamMap.subscribe(q => {
      const id = +(q.get('id') ?? 0), people = (q.get('people') ?? '').split(',').map(Number).filter(Boolean);
      this.want.set(id);
      untracked(() => this.named(people).then(found => { this.asked.set(found); if (found.length) this.load(); }));
    });
    // The sequence the address names is opened once the list is here.
    effect(() => {
      const id = this.want(), list = this.list();
      if (!list) return;
      untracked(() => {
        const s = list.find(x => x.id === id);
        if (s) this.show(s);
        else if (this.open()?.id) this.open.set(undefined);
      });
    });
    const stop = this.api.onChange(object => {
      if (object !== 'sequence' && object !== '*') return;
      this.load();
      this.mail.connections().then(c => this.conns.set(c), () => undefined);
    });
    effect(onCleanup => onCleanup(stop));
  }
  private readonly want = signal(0);

  protected async load() {
    this.failed.set('');
    try {
      this.list.set(await this.mail.sequences(this.ids()));
      const s = this.open();
      if (s?.id && !this.dirty()) this.show(this.list()!.find(x => x.id === s.id) ?? (s as Sequence));
    } catch (e) {
      if (!this.list()) this.failed.set(refusal(e).lines[0].text);
    }
  }

  private show(s: Editing) {
    const same = this.open()?.id === s.id;
    const e: Editing = { id: s.id, name: s.name, send_days: s.send_days, from_minute: s.from_minute, to_minute: s.to_minute, is_active: s.is_active, steps: s.steps.map(x => ({ ...x })) };
    this.saved.set(JSON.stringify(e));
    this.open.set(e);
    if (!same) { this.sel.set(0); this.errors.set({}); this.people.set(undefined); }
    if (s.id) this.mail.people(s.id).then(p => { this.people.set(p.people); this.hidden.set(p.hidden); }, () => this.people.set([]));
  }
  protected async start() {
    const first = this.templates()[0]?.id ?? null, sends = (this.conns() ?? (await this.mail.connections())).sequence_sends;
    this.saved.set('');
    this.sel.set(0);
    this.open.set({ name: '', ...sends, is_active: true, steps: [{ kind: 'mail', wait_days: 0, email_template_id: first, is_reply: false, task_subject: null }] });
  }
  protected set(change: Partial<Editing>) { this.errors.set({}); this.open.update(s => ({ ...s!, ...change })); }
  protected step(change: Partial<Step>) { this.set({ steps: this.open()!.steps.map((x, i) => (i === this.sel() ? { ...x, ...change } : x)) }); }
  protected addStep() {
    const s = this.open()!;
    this.set({ steps: [...s.steps, { kind: 'mail', wait_days: 3, email_template_id: [...s.steps].reverse().find(x => x.email_template_id)?.email_template_id ?? null, is_reply: true, task_subject: null }] });
    this.sel.set(s.steps.length);
    this.stepping.set(this.phone());
  }
  protected removeStep() {
    this.set({ steps: this.open()!.steps.filter((_, i) => i !== this.sel()) });
    this.sel.update(i => Math.max(0, i - 1));
  }
  protected day(d: number) {
    const s = this.open()!, on = s.send_days.includes('' + d), days = on ? s.send_days.replace('' + d, '') : [...s.send_days, '' + d].sort().join('');
    if (days) this.set({ send_days: days });
  }

  /** The company's working hours, for a sequence sending all day to go back to. */
  protected hoursOf() { const c = this.conns()?.sequence_sends; return c && !(c.from_minute === 0 && c.to_minute === 1440) ? { from_minute: c.from_minute, to_minute: c.to_minute } : { from_minute: 540, to_minute: 1020 }; }
  /** A wait as a length: a day is a day's length, up to a fortnight; beyond it the label says the rest. */
  protected lengthOf(days: number) { return Math.min(days, 14); }
  protected glyph(st: Step): Meaning { return st.kind === 'mail' ? 'mail' : st.task_type === 'Call' ? 'call' : 'task'; }
  protected title(st: Step) { return st.kind === 'task' ? st.task_subject || 'Task' : this.templates().find(t => t.id === st.email_template_id)?.name ?? 'Mail'; }
  protected pathWords(s: Sequence) { return s.steps.map(st => `${waitWords(st.wait_days)}: ${this.title(st)}`).join(', '); }
  protected stopped(why: string) { return this.list()?.find(x => x.id === this.open()?.id)?.stopped[why] ?? 0; }
  protected inNow(people: Enrolee[]) { return people.filter(p => p.state === 'active').length; }
  protected dots(p: Enrolee, steps: number): RunDot[] {
    // A reply or a booking ends it well at the step that led to it; any other stop is marked where the next step would have been.
    const good = p.stop_reason === 'replied' || p.stop_reason === 'booked', last = p.steps_done - 1;
    return Array.from({ length: steps }, (_, i) => (i < last || (i === last && !(p.state === 'stopped' && good)) ? 'ok' : i === last ? 'end' : i === p.steps_done && p.state === 'active' ? 'now' : i === p.steps_done && p.state === 'stopped' && !good ? 'stop' : ''));
  }
  protected where(p: Enrolee) {
    if (p.state === 'finished') return 'Finished';
    if (p.stop_reason === 'booked' && p.meeting) return p.meeting.cancelled ? t('sequences.booked_cancelled', 'Booked a meeting, since cancelled') : t('sequences.booked_for', 'Booked a meeting for {when}', { when: dayTime(p.meeting.start_at) });
    if (p.stop_reason === 'support_mailbox') return t('sequences.stopped_support', 'The sender’s address became a support mailbox');
    if (p.state === 'stopped') return stops.find(x => x[0] === p.stop_reason)?.[3] ?? 'Stopped by hand';
    if (p.held) return t('sequences.held', 'Held: its first mail waits on Prospecting');
    const steps = this.open()?.steps.length ?? 0, at = Math.min(p.steps_done + 1, steps);
    return p.next_at ? t('sequences.where_next', 'Step {at} of {of} · {when}', { at, of: steps, when: since(p.next_at) }) : t('sequences.where', 'Step {at} of {of}', { at, of: steps });
  }

  protected async save() {
    const s = this.open()!;
    if (this.busy()) return;
    this.busy.set(true);
    try {
      const made = await this.mail.saveSequence(s);
      this.saved.set(JSON.stringify(s));
      await this.load();
      this.toasts.show('Saved');
      this.router.navigate([], { queryParams: { id: made.id } });
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const key = line.field === 'name' || line.field.startsWith('steps.') ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      const at = Object.keys(errors).find(k => k.startsWith('steps.'));
      if (at) this.sel.set(+at.slice(6));
      this.errors.set(errors);
    } finally {
      this.busy.set(false);
    }
  }

  // ---- Who goes in.
  private async named(ids: number[]): Promise<Rec[]> {
    if (!ids.length) return [];
    const got = await Promise.all(['lead', 'contact'].filter(o => this.api.object(o) || !this.api.cat()).map(o => this.api.list(o, { scope: 'all', fields: ['name'], filters: [{ field: 'id', op: 'in', value: ids }], limit: 200 }).then(p => p.records, () => [] as Rec[])));
    return got.flat();
  }
  protected nameOf(id: number) { return [...this.asked(), ...this.picked()].find(p => p['id'] === id)?.['name'] ?? this.people()?.find(p => p.person_id === id)?.name ?? ''; }
  protected pick() {
    this.picked.set([]); this.result.set(undefined); this.said.set(''); this.q.set(''); this.found.set([]);
    this.picking.set(true);
  }
  protected async find(q: string) {
    const mine = ++this.finds;
    this.q.set(q);
    if (q.trim().length < 2) return this.found.set([]);
    const got = (await Promise.all(['lead', 'contact'].map(o => namesLike(this.http, o, q.trim()).catch(() => [])))).flat();
    if (mine === this.finds) this.found.set(got.filter(h => !this.pickedIds().includes(h.id)).slice(0, 6));
  }
  protected add(h: { id: number; name: string }) {
    this.picked.update(all => [...all, { id: h.id, name: h.name }]);
    this.q.set('');
    this.found.set([]);
  }
  protected unpick(id: number) { this.picked.update(all => all.filter(p => p['id'] !== id)); }
  /** Everyone in one of the person's lists of leads or contacts, up to one more than a sequence takes, so that too many is seen to be. */
  protected async fromView(key: string) {
    const [object, id] = key.split(':'), view = this.api.object(object)?.views?.find(v => v.id === +id);
    if (!view) return;
    const all: Rec[] = [];
    for (let after: string | undefined; all.length <= most;) {
      const page = await this.api.list(object, { scope: view.scope, filters: view.filters, fields: ['name'], limit: 100, after });
      all.push(...page.records);
      if (!(after = page.next)) break;
    }
    this.picked.set(all);
  }

  protected async enrolIn(s: { id?: number; name: string }, people: number[]) {
    this.busy.set(true);
    this.said.set(''); this.noBox.set(false);
    try {
      const r = await this.mail.enrol(s.id!, people);
      this.mail.work();
      if (this.picking()) {
        this.result.set(r);
      } else {
        this.toasts.show(r.skipped.length ? `${plural(r.enrolled, 'person', 'people')} enrolled in ${s.name}, ${r.skipped.length} left out` : `${plural(r.enrolled, 'person', 'people')} enrolled in ${s.name}`);
        this.router.navigate([], { queryParams: { id: s.id } });
      }
      this.load();
    } catch (e) {
      const told = refusal(e);
      this.noBox.set(told.status === 409);
      if (this.picking()) this.said.set(told.lines.map(l => l.text).join(' '));
      else this.toasts.show(told.lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
  protected async stop(p: Enrolee) {
    try {
      await this.mail.stop(p.id);
      this.toasts.show(`Stopped for ${p.name}`);
      this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
