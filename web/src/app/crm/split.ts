import { Component, computed, inject, input, output, signal } from '@angular/core';
import { Api, Rec, refusal } from '../base/api';
import { Reader } from '../base/record/api';
import { t } from '../base/i18n';
import { Dialog } from '../base/form/form';
import { dayTime } from '../base/format';
import { Glyph, Info, Priority } from '../base/marks/marks';
import { CaseRef, Said, Support } from './support';

let sheets = 0;

/** A message's own words on one line, without what it quotes. */
const lead = (body: string) => body.split('\n').map(l => l.trim()).filter(l => l && !l.startsWith('>')).join(' ');
/** A new case's subject from the message it starts at: the message's own subject, where it has one, else its first words. */
function subjectOf(m: Said) {
  const own = (m.subject ?? '').replace(/^\s*((re|fwd?|aw|sv)\s*:\s*)+/i, '').replace(/\[#[0-9A-Za-z-]{1,20}\]/g, '').trim(), words = lead(m.body);
  return own || (words.length <= 80 ? words : words.slice(0, Math.max(words.lastIndexOf(' ', 79), 40)) + '…');
}

/**
 * A customer's second problem made a case of its own: its subject, filled from the message it
 * starts at; the customer's messages from there on, that one ticked, to take along; and whose it
 * is and how pressing, as the new case form gives them: the case's team, nobody on it unless
 * picked, its priority. The case's first message, if taken, is copied and stays.
 *
 *   <app-split [kase]="rec" [messages]="later" [opening]="first" [teams]="teams" [people]="readers" (made)="split($event)" (closed)="splitting.set(undefined)" />
 */
@Component({
  selector: 'app-split',
  imports: [Dialog, Glyph, Info, Priority],
  template: `
    <app-dialog [open]="true" [wide]="true" (closed)="closed.emit()">
      <span head class="sv-head"><app-i m="split-off" /><h2>{{ t('split.title', 'Split into a new case') }}</h2></span>
      <div class="dialog-body sp">
        <div class="field">
          <label [for]="uid + 's'">{{ t('split.subject', 'Subject') }}</label>
          <input [id]="uid + 's'" type="text" maxlength="255" [value]="subject()" (input)="subject.set($any($event.target).value)" />
        </div>
        <fieldset class="sp-take">
          <legend class="field-label">{{ t('split.takes', 'Messages it takes') }}<app-info [text]="t('split.takes_about', 'Each moves to the new case with its files, and this case keeps a line where it stood. A later mail answering one goes to the new case. Nobody is mailed.')" /></legend>
          @for (m of messages(); track m.id) {
            <label class="sp-m" [class.on]="picked().has(m.id)">
              <input type="checkbox" [checked]="picked().has(m.id)" (change)="tick(m.id)" />
              <span class="sp-w"><span class="sp-t">{{ lead(m.body) }}</span>
                <span class="meta">{{ dayTime(m.occurred_at) }}@if (m.files.length) {<app-i m="attach" [s]="12" />}@if (m.id === opening()) {<span class="sp-copy">{{ t('split.copied', 'Copied: it opened this case, so it stays here too') }}</span>}</span>
              </span>
            </label>
          }
        </fieldset>
        @if (!api.cat()?.alone) {
          <div class="form-row sp-who">
            <div class="field">
              <label [for]="uid + 't'">{{ t('split.team', 'Team') }}</label>
              <select [id]="uid + 't'" #ts (change)="pickTeam(ts.value ? +ts.value : null)">
                <option value="" [selected]="team() == null">{{ t('split.no_team', 'No team') }}</option>
                @for (tm of teams(); track tm['id']) {<option [value]="tm['id']" [selected]="team() === tm['id']">{{ tm['name'] }}</option>}
              </select>
            </div>
            <div class="field">
              <label [for]="uid + 'p'">{{ t('split.person', 'Person') }}</label>
              <select [id]="uid + 'p'" #ps (change)="person.set(ps.value ? +ps.value : null)">
                <option value="" [selected]="person() == null">{{ team() != null ? t('split.anyone_in', 'Anyone in {team}', { team: teamName() }) : t('split.nobody', 'Nobody yet') }}</option>
                @for (p of people(); track p.id) {<option [value]="p.id" [selected]="person() === p.id">{{ p.name }}</option>}
              </select>
            </div>
          </div>
        }
        <div class="field">
          <span class="field-label" [id]="uid + 'r'">{{ t('split.priority', 'Priority') }}</span>
          <div class="choices sp-pr" role="radiogroup" [attr.aria-labelledby]="uid + 'r'">
            @for (v of levels(); track v.value) {<label class="chip"><input type="radio" [name]="uid + 'r'" [checked]="priority() === v.value" (change)="priority.set(v.value)" /><app-priority [level]="v.value" />{{ v.label }}</label>}
          </div>
        </div>
        @if (wrong()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ wrong() }}</p>}
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn quiet" (click)="closed.emit()">{{ t('split.cancel', 'Cancel') }}</button>
        <button type="button" class="btn primary" [disabled]="busy()" (click)="go()"><app-i m="split-off" [s]="18" />{{ t('split.go', 'Split') }}</button>
      </footer>
    </app-dialog>
  `,
})
export class Split {
  readonly kase = input.required<Rec>();
  /** The customer's messages on the case from the one the split starts at, in the order they were written. */
  readonly messages = input.required<Said[]>();
  /** The message the case was opened by, if it is among them: taken, it is copied. */
  readonly opening = input(0);
  readonly teams = input<Rec[]>([]);
  readonly people = input<Reader[]>([]);
  readonly made = output<CaseRef>();
  readonly closed = output();
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  protected readonly t = t;
  protected readonly lead = lead;
  protected readonly dayTime = dayTime;
  protected readonly uid = `sp${++sheets}`;
  protected readonly picked = signal(new Set<number>());
  protected readonly subject = signal('');
  protected readonly team = signal<number | null>(null);
  protected readonly person = signal<number | null>(null);
  protected readonly priority = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  protected readonly levels = computed(() => (this.api.field('case', 'priority')?.values ?? []).filter(v => v.is_active));
  protected readonly teamName = computed(() => this.teams().find(x => x['id'] === this.team())?.['name'] ?? '');

  ngOnInit() {
    const k = this.kase(), first = this.messages()[0];
    this.picked.set(new Set([first.id]));
    this.subject.set(subjectOf(first));
    this.team.set(k['owner_team_id'] ?? null);
    this.priority.set(k['priority'] ?? this.levels().find(v => v.is_default)?.value ?? null);
  }

  protected tick(id: number) {
    this.picked.update(s => { const n = new Set(s); n.has(id) ? n.delete(id) : n.add(id); return n; });
    this.wrong.set('');
  }
  /** A team picked hands the new case to the team, nobody on it yet; a person is picked after, if anyone. */
  protected pickTeam(id: number | null) {
    this.team.set(id);
    this.person.set(null);
  }

  protected async go() {
    if (!this.picked().size) return void this.wrong.set(t('split.pick_one', 'Tick a message for the new case to take.'));
    this.busy.set(true);
    try {
      const values: Rec = { subject: this.subject().trim(), priority: this.priority() };
      if (!this.api.cat()?.alone) Object.assign(values, { owner_team_id: this.team(), owner_id: this.person() });
      this.made.emit(await this.desk.split(this.kase()['id'], [...this.picked()], values));
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
