import { Component, ViewEncapsulation, computed, inject, input, output, resource, signal } from '@angular/core';
import { Rec, linkedApps, refusal } from '../base/api';
import { Doc } from '../base/editor/doc';
import { Editor } from '../base/editor/editor';
import { called } from '../base/format';
import { Dialog } from '../base/form/form';
import { t } from '../base/i18n';
import { LinkedApi, There } from '../base/linked/api';
import { Logo } from '../base/linked/logo';
import { Glyph, Status } from '../base/marks/marks';
import { Escalating, Support } from './support';

const tones: Record<string, string> = { progress: 'new', done: 'solved' };

/**
 * A case handed to those who mend what it is about: an issue made in the linked app, filled in from the case, or one that
 * exists, found by its key or its words.
 *
 *   <app-escalate [kase]="rec" (made)="escalated($event)" (closed)="escalating.set(false)" />
 */
@Component({
  selector: 'app-escalate',
  imports: [Dialog, Editor, Glyph, Logo, Status],
  styleUrl: './escalate.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <app-dialog [open]="true" [wide]="true" (closed)="closed.emit()">
      <span head class="sv-head"><app-logo [of]="there()" /><h2>{{ t('escalate.title', 'Escalate {case}', { case: called(kase()['number']) }) }}</h2></span>
      <div class="dialog-body esc">
        <div class="seg" role="radiogroup" [attr.aria-label]="t('escalate.which', 'New or existing')">
          <button type="button" role="radio" [class.on]="!exists()" [attr.aria-checked]="!exists()" (click)="exists.set(false)">{{ t('escalate.new', 'New issue') }}</button>
          <button type="button" role="radio" [class.on]="exists()" [attr.aria-checked]="exists()" (click)="exists.set(true)">{{ t('escalate.existing', 'Existing issue') }}</button>
        </div>
        @if (exists()) {
          <input class="in" type="search" autofocus [attr.aria-label]="t('escalate.find', 'Find an issue')" [placeholder]="t('escalate.find_hint', 'A key, or words of the summary')" #box (input)="seek(box.value)" />
          <div class="cp-list" role="listbox" [attr.aria-label]="t('escalate.issues', 'Issues')">
            @for (x of found(); track x.id) {
              <button type="button" class="cp-opt" role="option" aria-selected="false" [disabled]="busy()" (click)="link(x)"><span><span class="t">{{ x.title }}</span><span class="meta">{{ x.key }}</span></span><app-status [tone]="tones[x.tone ?? ''] ?? ''">{{ x.status }}</app-status></button>
            } @empty {
              @if (sought()) {<p class="dk-none">{{ t('escalate.none', 'No issue has these words') }}</p>}
            }
          </div>
        } @else if (draft.hasValue()) {
          <div class="form-row">
            <div class="field"><label for="esc-p">{{ t('escalate.project', 'Project') }}</label><select id="esc-p" #p (change)="project.set(p.value)">@for (x of draft.value().projects; track x.key) {<option [value]="x.key" [selected]="x.key === at()?.key">{{ x.name }}</option>}</select></div>
            <div class="field"><label for="esc-t">{{ t('escalate.type', 'Type') }}</label><select id="esc-t" #y (change)="type.set(y.value)">@for (x of at()?.types; track x) {<option [value]="x" [selected]="x === kind()">{{ x }}</option>}</select></div>
            <div class="field"><label for="esc-r">{{ t('escalate.priority', 'Priority') }}</label><select id="esc-r" #r (change)="priority.set(r.value)">@for (x of draft.value().priorities; track x) {<option [value]="x" [selected]="x === (priority() ?? draft.value().priority)">{{ x }}</option>}</select></div>
          </div>
          <div class="field"><label for="esc-s">{{ t('escalate.summary', 'Summary') }}</label><input id="esc-s" type="text" maxlength="255" #s [value]="summary() ?? draft.value().summary" (input)="summary.set(s.value)" /></div>
          <div class="field"><span class="field-label">{{ t('escalate.description', 'Description') }}</span><app-editor class="esc-d" [value]="draft.value().description" [label]="t('escalate.description', 'Description')" (changed)="words.set($event)" /></div>
        } @else if (!draft.error()) {
          <div class="esc-w" role="status" [attr.aria-label]="t('escalate.asking', 'Asking {name}', { name: there().name })"><span class="skel"></span><span class="skel"></span><span class="skel tall"></span></div>
        }
        @if (wrong() || (!exists() && refused()); as e) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>}
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn quiet" (click)="closed.emit()">{{ t('common.cancel', 'Cancel') }}</button>
        @if (!exists()) {<button type="button" class="btn primary" [disabled]="busy() || !draft.hasValue()" (click)="go()">{{ t('escalate.go', 'Escalate') }}</button>}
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
  protected readonly refused = computed(() => (this.draft.error() ? refusal((this.draft.error() as { cause?: unknown }).cause ?? this.draft.error()).lines[0].text : ''));
  protected readonly project = signal('');
  protected readonly type = signal('');
  protected readonly priority = signal<string | undefined>(undefined);
  protected readonly summary = signal<string | undefined>(undefined);
  protected readonly words = signal<Doc | undefined>(undefined);
  protected readonly at = computed(() => this.draft.value()?.projects.find(p => p.key === (this.project() || this.draft.value()!.project)));
  protected readonly kind = computed(() => [this.type(), this.draft.value()?.type].find(x => x && this.at()?.types.includes(x)) ?? this.at()?.types[0] ?? '');
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  protected readonly found = signal<There[]>([]);
  protected readonly sought = signal(false);
  private wait?: ReturnType<typeof setTimeout>;

  protected seek(q: string) {
    clearTimeout(this.wait);
    this.sought.set(false);
    if (!q.trim()) return this.found.set([]);
    this.wait = setTimeout(() => this.linked.findThere('projects', 'issue', q).then(all => { this.found.set(all); this.sought.set(true); this.wrong.set(''); }, e => this.wrong.set(refusal(e).lines[0].text)), 350);
  }
  protected link(x: There) { return this.does(() => this.linked.bind('case', this.kase()['id'], 'projects', 'issue', x.id)); }
  protected go() {
    const d = this.draft.value()!;
    return this.does(() => this.desk.escalate(this.kase()['id'], { project: this.at()!.key, type: this.kind(), priority: this.priority() ?? d.priority, summary: this.summary() ?? d.summary, description: this.words() ?? d.description }));
  }
  private async does(what: () => Promise<There>) {
    this.busy.set(true);
    this.wrong.set('');
    try { this.made.emit(await what()); } catch (e) { this.wrong.set(refusal(e).lines.map(l => l.text).join(' ')); } finally { this.busy.set(false); }
  }
}
