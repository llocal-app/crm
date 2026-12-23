import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, linkedSignal, output, resource, signal, untracked, viewChild } from '@angular/core';
import { Rec, linkedApps, refusal } from '../base/api';
import { Doc } from '../base/editor/doc';
import { Editor } from '../base/editor/editor';
import { called, list } from '../base/format';
import { Dialog } from '../base/form/form';
import { t } from '../base/i18n';
import { LinkedApi, There } from '../base/linked/api';
import { Logo } from '../base/linked/logo';
import { Glyph, Status } from '../base/marks/marks';
import { Needed, blankOf } from './needed';
import { Escalating, Support, Where } from './support';

const tones: Record<string, string> = { progress: 'new', done: 'solved', out: 'solved', dropped: 'closed' };

/**
 * A case handed to those who mend what it is about: an issue made in the linked app, filled in from the case, or one that
 * exists, found by its key or its words.
 *
 *   <app-escalate [kase]="rec" (made)="escalated($event)" (closed)="escalating.set(false)" />
 */
@Component({
  selector: 'app-escalate',
  imports: [Dialog, Editor, Glyph, Logo, Needed, Status],
  styleUrl: './escalate.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <app-dialog [open]="true" [wide]="true" [held]="!exists()" (closed)="closed.emit()">
      <span head class="sv-head"><app-logo [of]="there()" /><h2>{{ t('escalate.title', 'Escalate {case}', { case: called(kase()['number']) }) }}</h2></span>
      <div class="dialog-body esc">
        <div class="seg" role="radiogroup" [attr.aria-label]="t('escalate.which', 'New or existing')">
          <button type="button" role="radio" [class.on]="!exists()" [attr.aria-checked]="!exists()" (click)="exists.set(false)">{{ t('escalate.new', 'New issue') }}</button>
          <button type="button" role="radio" [class.on]="exists()" [attr.aria-checked]="exists()" (click)="exists.set(true)">{{ t('escalate.existing', 'Existing issue') }}</button>
        </div>
        @if (exists()) {
          @if (picked(); as x) {
            <div class="esc-it"><span class="t"><b>{{ x.key }}</b> {{ x.title }}</span><app-status [tone]="x.look ?? tones[x.tone ?? ''] ?? ''">{{ x.status }}</app-status><button type="button" class="btn quiet sm" (click)="picked.set(undefined)">{{ t('escalate.other', 'Choose another') }}</button></div>
            @if (draft.hasValue()) {<div class="field"><span class="field-label">{{ t('escalate.words', 'What the customer says, as a comment on it') }}</span><app-editor class="esc-d" [value]="draft.value().description" [label]="t('escalate.words', 'What the customer says, as a comment on it')" (changed)="words.set($event)" /></div>}
          } @else {
            <input class="in" type="search" role="combobox" aria-expanded="true" aria-controls="esc-l" [attr.aria-activedescendant]="found().length ? 'esc-o' + on() : null" [attr.aria-label]="t('escalate.find', 'Find an issue')" [placeholder]="t('escalate.find_hint', 'A key, or words of the summary')" [value]="kase()['subject'] ?? ''" #box (input)="seek(box.value)" (keydown)="key($event)" />
            <div class="cp-list" role="listbox" id="esc-l" [attr.aria-label]="t('escalate.issues', 'Issues')">
              @for (x of found(); track x.id) {
                <button type="button" class="cp-opt" role="option" tabindex="-1" [id]="'esc-o' + $index" [class.on]="$index === on()" [attr.aria-selected]="$index === on()" (pointermove)="on.set($index)" (click)="picked.set(x)"><span><span class="t">{{ x.title }}</span><span class="meta">{{ x.key }}</span></span><app-status [tone]="x.look ?? tones[x.tone ?? ''] ?? ''">{{ x.status }}</app-status></button>
              } @empty {
                @if (sought()) {<p class="dk-none">{{ t('escalate.none', 'No issue has these words') }}</p>}
              }
            </div>
          }
        } @else if (draft.hasValue()) {
          <div class="form-row">
            <div class="field"><label for="esc-p">{{ t('escalate.project', 'Project') }}</label><select id="esc-p" #p (change)="project.set(p.value)">@for (x of where()!.projects; track x.key) {<option [value]="x.key" [selected]="x.key === at()?.key">{{ x.name }}</option>}</select></div>
            <div class="field"><label for="esc-t">{{ t('escalate.type', 'Type') }}</label><select id="esc-t" #y (change)="type.set(y.value)">@for (x of at()?.types; track x) {<option [value]="x" [selected]="x === kind()">{{ x }}</option>}</select></div>
            <div class="field"><label for="esc-r">{{ t('escalate.priority', 'Priority') }}</label><select id="esc-r" #r (change)="priority.set(r.value)">@for (x of where()!.priorities; track x) {<option [value]="x" [selected]="x === (priority() ?? draft.value().priority)">{{ x }}</option>}</select></div>
          </div>
          <div class="field"><label for="esc-s">{{ t('escalate.summary', 'Summary') }}</label><input id="esc-s" type="text" maxlength="255" #s [value]="summary() ?? draft.value().summary" (input)="summary.set(s.value)" /></div>
          @if (where()!.needs.length) {<div class="form-row esc-n"><app-needed [needs]="where()!.needs" [rec]="fields()" [missing]="missing()" (changed)="fields.set($event); missing.set([])" /></div>}
          <div class="field"><span class="field-label">{{ t('escalate.description', 'Description') }}</span><app-editor class="esc-d" [value]="draft.value().description" [label]="t('escalate.description', 'Description')" (changed)="words.set($event)" /></div>
        } @else if (!draft.error()) {
          <div class="esc-w" role="status" [attr.aria-label]="t('escalate.asking', 'Asking {name}', { name: there().name })"><span class="skel"></span><span class="skel"></span><span class="skel tall"></span></div>
        }
        @if (draft.value()?.files; as n) {@if (!exists() || picked()) {<p class="meta">{{ t('escalate.files', '{n, plural, one {The case’s file stays} other {The case’s # files stay}} here, a click away for whoever may read the case.', { n }) }}</p>}}
        @if (wrong() || (!exists() && refused()); as e) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>}
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn quiet" (click)="closed.emit()">{{ t('common.cancel', 'Cancel') }}</button>
        @if (!exists()) {<button type="button" class="btn primary" [disabled]="busy() || !draft.hasValue() || asks.isLoading()" (click)="go()">{{ t('escalate.go', 'Escalate') }}</button>} @else if (picked(); as x) {<button type="button" class="btn primary" [disabled]="busy()" (click)="link(x)">{{ t('escalate.link', 'Link') }}</button>}
      </footer>
    </app-dialog>
  `,
})
export class Escalate {
  readonly kase = input.required<Rec>();
  readonly made = output<There>();
  readonly closed = output();
  private readonly desk = inject(Support);
  private readonly linked = inject(LinkedApi);
  protected readonly t = t;
  protected readonly called = called;
  protected readonly tones = tones;
  protected readonly there = computed(() => linkedApps().find(a => a.slug === 'projects')!);
  protected readonly exists = signal(false);
  protected readonly draft = resource<Escalating, number>({ params: () => this.kase()['id'], loader: ({ params }) => this.desk.escalating(params) });
  protected readonly project = signal('');
  protected readonly type = signal('');
  protected readonly priority = signal<string | undefined>(undefined);
  protected readonly summary = signal<string | undefined>(undefined);
  protected readonly words = signal<Doc | undefined>(undefined);
  protected readonly asks = resource({ params: () => (this.project() || this.type() ? { project: this.project(), type: this.type() } : undefined), loader: ({ params }) => this.desk.whereTo(params.project || this.draft.value()!.project, params.type) });
  protected readonly refused = computed(() => { const e = this.draft.error() ?? this.asks.error(); return e ? refusal((e as { cause?: unknown }).cause ?? e).lines[0].text : ''; });
  /** Where it goes and what that asks for: what the server said last, while it is asked anew. */
  protected readonly where = linkedSignal<Where | undefined, Where | undefined>({ source: () => (this.asks.hasValue() ? this.asks.value() : this.asks.isLoading() ? undefined : this.draft.value()), computation: (now, was) => now ?? was?.value });
  protected readonly at = computed(() => this.where()?.projects.find(p => p.key === (this.project() || this.where()!.project)));
  protected readonly kind = computed(() => (this.asks.isLoading() && this.type()) || (this.where()?.type ?? ''));
  protected readonly fields = signal<Rec>({});
  protected readonly missing = signal<string[]>([]);
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  protected readonly found = signal<There[]>([]);
  protected readonly sought = signal(false);
  protected readonly on = signal(0);
  protected readonly picked = signal<There | undefined>(undefined);
  private readonly box = viewChild<ElementRef<HTMLInputElement>>('box');
  private wait?: ReturnType<typeof setTimeout>;

  constructor() {
    effect(() => {
      const box = this.box()?.nativeElement;
      if (!box) return;
      box.focus();
      box.select();
      untracked(() => this.show(this.desk.issuesLike(this.kase()['id'])));
    });
  }

  private asked = 0;
  private show(all: Promise<There[]>) {
    const mine = ++this.asked, last = (then: () => void) => mine === this.asked && then();
    all.then(found => last(() => { this.found.set(found); this.on.set(0); this.sought.set(true); this.wrong.set(''); }), e => last(() => this.wrong.set(refusal(e).lines[0].text)));
  }
  protected key(e: KeyboardEvent) {
    const n = this.found().length, by = ({ ArrowDown: 1, ArrowUp: n - 1 } as Record<string, number>)[e.key];
    if (e.key === 'Enter' && n) this.picked.set(this.found()[this.on()]);
    else if (!by || !n) return;
    else this.on.update(i => (i + by) % n);
    e.preventDefault();
  }

  protected seek(q: string) {
    clearTimeout(this.wait);
    this.asked++;
    this.sought.set(false);
    if (!q.trim()) return this.found.set([]);
    this.wait = setTimeout(() => this.show(this.linked.findThere('projects', 'issue', q)), 350);
  }
  protected link(x: There) { return this.does(() => this.desk.linkIssue(this.kase()['id'], x.key!, this.words() ?? this.draft.value()!.description)); }
  protected go() {
    const d = this.draft.value()!, needs = this.where()!.needs, blank = blankOf(needs, this.fields());
    this.missing.set(blank.map(n => n.name));
    if (blank.length) return void this.wrong.set(t('escalate.needed', '{project} needs {fields}', { project: this.at()!.name, fields: list(blank.map(n => n.label)) }));
    return this.does(() => this.desk.escalate(this.kase()['id'], { project: this.at()!.key, type: this.kind(), priority: this.priority() ?? d.priority, summary: this.summary() ?? d.summary, description: this.words() ?? d.description, fields: Object.fromEntries(needs.map(n => [n.name, this.fields()[n.name]])) }));
  }
  private async does(what: () => Promise<There>) {
    this.busy.set(true);
    this.wrong.set('');
    try { this.made.emit(await what()); } catch (e) { this.wrong.set(refusal(e).lines.map(l => l.text).join(' ')); } finally { this.busy.set(false); }
  }
}
