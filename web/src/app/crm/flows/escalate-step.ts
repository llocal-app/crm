import { Component, computed, inject, input, linkedSignal, resource } from '@angular/core';
import { Rec, refusal } from '../../base/api';
import type { FlowStep } from '../../base/flows/step';
import { t } from '../../base/i18n';
import { Late } from '../../base/marks/marks';
import { Needed } from '../needed';
import { Support, Where } from '../support';

/** A flow's escalation: the project, and what that asks of every issue. The case gives the rest, as with the button. */
@Component({
  selector: 'app-escalate-step',
  imports: [Late, Needed],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    <div class="field"><label [for]="f.id + 'pr'">{{ t('escalate.project', 'Project') }}</label><select [id]="f.id + 'pr'" [class.invalid]="!!f.bad('project')" (change)="f.patch({ project: $any($event.target).value, type: undefined, fields: undefined })">
      <option value="">{{ t('in.choose', 'Choose') }}</option>@for (x of where()?.projects; track x.key) {<option [value]="x.key" [selected]="x.key === s['project']">{{ x.name }}</option>}</select>
      @if (f.bad('project')?.text ?? gone(); as said) {<app-late>{{ said }}</app-late>}@if (asks.error(); as e) {<app-late>{{ why(e) }}</app-late>}</div>
    @if (s['project'] && where()?.project === s['project'] && where(); as w) {
      <div class="field"><label [for]="f.id + 'ty'">{{ t('escalate.type', 'Type') }}</label><select [id]="f.id + 'ty'" (change)="f.patch({ type: $any($event.target).value, fields: undefined })">@for (x of types(); track x) {<option [value]="x" [selected]="x === w.type">{{ x }}</option>}</select>
        @if (f.bad('type'); as e) {<app-late>{{ e.text }}</app-late>}</div>
      <div class="field"><label [for]="f.id + 'py'">{{ t('escalate.priority', 'Priority') }}</label><select [id]="f.id + 'py'" (change)="f.patch({ priority: $any($event.target).value || undefined })"><option value="">{{ t('escalate.as_case', 'As the case’s') }}</option>@for (x of w.priorities; track x) {<option [value]="x" [selected]="x === s['priority']">{{ x }}</option>}</select></div>
      <app-needed [needs]="w.needs" [rec]="fields()" [missing]="missing()" (changed)="f.patch({ fields: $event })" />
      @for (n of missing(); track n) {<app-late>{{ f.bad('fields.' + n)!.text }}</app-late>}
    }`,
})
export class EscalateStep {
  readonly at = input.required<FlowStep>();
  private readonly desk = inject(Support);
  protected readonly t = t;
  protected readonly why = (e: unknown) => refusal((e as { cause?: unknown }).cause ?? e).lines[0].text;
  private readonly project = computed<string>(() => this.at().step()['project'] ?? '');
  private readonly type = computed<string>(() => this.at().step()['type'] ?? '');
  protected readonly asks = resource({ params: () => ({ project: this.project(), type: this.type() }), loader: ({ params }) => this.desk.whereTo(params.project, params.type) });
  protected readonly where = linkedSignal<Where | undefined, Where | undefined>({ source: () => (this.asks.hasValue() ? this.asks.value() : undefined), computation: (now, was) => now ?? was?.value });
  /** Said before a save is refused for it: the project chosen takes no issue from whoever looks. */
  protected readonly gone = computed(() => (this.project() && this.asks.hasValue() && !this.asks.value().project ? t('flow.escalate_gone', 'You can’t make issues in {project}: choose another project.', { project: this.project() }) : ''));
  protected readonly types = computed(() => this.where()?.projects.find(p => p.key === this.project())?.types ?? []);
  protected readonly fields = computed<Rec>(() => this.at().step()['fields'] ?? {});
  protected readonly missing = computed(() => (this.where()?.needs ?? []).map(n => n.name).filter(n => this.at().bad('fields.' + n)));
}
