import { Component, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../../base/api';
import { Typed } from '../../base/form/typed';
import type { FlowStep } from '../../base/flows/step';
import { t } from '../../base/i18n';
import { Glyph, Info, Late } from '../../base/marks/marks';
import { FormulaBox } from '../../base/setup/formula';

@Component({
  selector: 'app-mail-step',
  imports: [FormulaBox, Info, Late, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    <div class="field"><label [for]="f.id + 't'">{{ t('flow.step.email', 'Email') }}</label><select [id]="f.id + 't'" [class.invalid]="!!f.bad('template')" (change)="f.patch({ template: +$any($event.target).value })"><option value="0">{{ t('in.choose', 'Choose') }}</option>@for (x of f.choices(); track x.id) {<option [value]="x.id" [selected]="s['template'] === x.id">{{ x.name }}</option>}</select>@if (f.bad('template'); as e) {<app-late>{{ e.text }}</app-late>}
      <a class="btn quiet sm fl-tpl" routerLink="/templates" [queryParams]="s['template'] ? { id: s['template'] } : { new: 1 }">{{ s['template'] ? t('flow.step.edit_template', 'Edit this template') : t('flow.step.write_template', 'Write a template') }}</a></div>
    <div class="field"><label [for]="f.id + 'to'">{{ t('flow.step.to', 'To') }}<app-info [text]="t('flow.step.to_about', 'A formula that gives the address, like Contact.Email. Left empty, it is the record’s own Email.')" /></label><app-formula [inputId]="f.id + 'to'" [rows]="1" [placeholder]="t('flow.step.email', 'Email')" [value]="s['to'] ?? ''" (valueChange)="f.patch({ to: $event })" [fields]="f.fields()" [error]="f.bad('to')?.text" [pos]="f.bad('to')?.pos" /></div>
  `,
})
export class MailStep {
  readonly at = input.required<FlowStep>();
  protected readonly t = t;
}

@Component({
  selector: 'app-skills-step',
  imports: [Info, Late, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    <div class="field"><span class="field-label">{{ t('flow.skills', 'Skills it needs') }}<app-info [text]="t('flow.skills_about', 'Added to what the case already needs: whoever takes it holds every one. Setup’s Skills makes them.')" /></span>
      <div class="fs-sk">
        @for (x of f.choices(); track x.id) {@if (x.is_active || has(x.id)) {
          <label class="chip pickc"><input type="checkbox" [checked]="has(x.id)" (change)="f.patch({ skills: $any($event.target).checked ? [...picked(), x.id] : without(x.id) })" />{{ x.name }}<span class="meta">{{ x.group }}</span></label>
        }} @empty {<a class="meta" routerLink="/setup/skills">{{ t('flow.make_skills', 'Make skills first') }}</a>}
      </div>@if (f.bad('skills'); as e) {<app-late>{{ e.text }}</app-late>}</div>
  `,
})
export class SkillsStep {
  readonly at = input.required<FlowStep>();
  protected readonly t = t;
  protected picked(): number[] { return this.at().step()['skills'] ?? []; }
  protected has(id: number) { return this.picked().includes(id); }
  protected without(id: number) { return this.picked().filter(x => x !== id); }
}

@Component({
  selector: 'app-enrol-step',
  imports: [Info, Late, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    <div class="field"><label [for]="f.id + 'sq'">{{ t('flow.sequence', 'Sequence') }}<app-info [text]="t('flow.enrol_about', 'The lead or contact is enrolled from its owner’s mailbox. Someone who opted out of mail, or has no address, is passed over.')" /></label>
      <select [id]="f.id + 'sq'" [class.invalid]="!!f.bad('sequence')" (change)="f.patch({ sequence: +$any($event.target).value || undefined })"><option value="0">{{ t('in.choose', 'Choose') }}</option>@for (q of f.choices(); track q.id) {@if (q.is_active || q.id === s['sequence']) {<option [value]="q.id" [selected]="s['sequence'] === q.id">{{ q.name }}</option>}}</select>
      @if (!f.choices().length) {<a class="meta" routerLink="/sequences">{{ t('flow.make_sequence', 'Make a sequence first') }}</a>}@if (f.bad('sequence'); as e) {<app-late>{{ e.text }}</app-late>}</div>
  `,
})
export class EnrolStep {
  readonly at = input.required<FlowStep>();
  protected readonly t = t;
}

@Component({
  selector: 'app-task-step',
  imports: [Glyph, Info, Late, Typed],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    <div class="field"><label [for]="f.id + 'm'">{{ t('move.act.subject', 'Subject') }}<app-info [text]="f.merge" /></label><input [id]="f.id + 'm'" [value]="s.message ?? ''" [placeholder]="t('flow.like.task', 'Call about {name}', { name: field })" [class.invalid]="!!f.bad('message')" (input)="f.patch({ message: $any($event.target).value })" />@if (f.bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
    <div class="field"><label [for]="f.id + 'w'">{{ t('flow.step.for', 'For') }}</label><select [id]="f.id + 'w'" [class.invalid]="!!f.bad('')" (change)="f.toWhom($any($event.target).value)">
      <option value="owner" [selected]="!!s.owner">{{ t('flow.step.owner', 'The record’s owner') }}</option>
      <option value="manager" [selected]="!!s.manager">{{ t('flow.owners_manager', 'The owner’s manager') }}</option>
      <optgroup [label]="t('flow.step.one_person', 'One person')">@for (p of f.people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
      <optgroup [label]="t('flow.step.members_turn', 'A team’s members, in turn')">@for (g of f.picks().access?.teams ?? []; track g.id) {<option [value]="'round:' + g.id" [selected]="s.round === g.id">{{ t('flow.step.team_turn', '{team}, in turn', { team: g.name }) }}</option>}</optgroup>
    </select>@if (s.manager) {<span class="meta">{{ t('flow.step.manager_about', 'A Manager who shares a team with the owner; the owner, if none does.') }}</span>}</div>
    <div class="field"><label [for]="f.id + 'd'">{{ t('flow.step.due', 'Due, days after it is made') }}</label><input [id]="f.id + 'd'" type="number" min="0" max="366" step="1" class="fs-n" [typed]="s.days ?? 0" [class.invalid]="!!f.bad('days')" (input)="f.patch({ days: +$any($event.target).value || undefined })" />@if (f.bad('days'); as e) {<app-late>{{ e.text }}</app-late>}</div>
    <p class="fs-tie"><app-i m="link" [s]="16" />{{ t('flow.step.tied', 'Tied to the {object} that started the flow: it shows on its page.', { object: api.object(f.spec().object ?? '')?.label?.toLowerCase() ?? '' }) }}</p>
  `,
})
export class TaskStep {
  readonly at = input.required<FlowStep>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly field = '{{Name}}';
}
