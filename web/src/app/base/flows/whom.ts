import { Component, computed, inject, input } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { own } from './kinds';
import type { FlowStep } from './step';

type Sort = 'owner' | 'manager' | 'person' | 'field' | 'role' | 'team' | 'one' | 'user';

@Component({
  selector: 'app-flow-whom',
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    <div class="field"><label [for]="f.id + 'w'">{{ label() || t('flow.step.whom', 'Whom') }}</label><select [id]="f.id + 'w'" [class.invalid]="!!f.bad('')" (change)="f.toWhom($any($event.target).value)"><option value="">{{ none() || t('in.choose', 'Choose') }}</option>
      @if (offered().includes('owner')) {<option value="owner" [selected]="!!s.owner">{{ owner }}</option>}
      @if (offered().includes('manager')) {<option value="manager" [selected]="!!s.manager">{{ t('flow.owners_manager', 'The owner’s manager') }}</option>}
      @if (offered().includes('person')) {<option value="person" [selected]="!!s.person">{{ t('flow.step.who_did', 'Whoever set it off') }}</option>}
      @if (offered().includes('field') && named().length) {<optgroup [label]="t('flow.step.named', 'Whoever a field names')">@for (n of named(); track n[0]) {<option [value]="'field:' + n[0]" [selected]="s.field === n[0]">{{ n[1] }}</option>}</optgroup>}
      @if (offered().includes('role')) {<optgroup [label]="t('flow.step.role', 'Everyone who holds a role')">@for (r of f.picks().access?.roles ?? []; track r.name) {<option [value]="'role:' + r.name" [selected]="s.role === r.name">{{ t('flow.step.every_role', 'Every {role}', { role: r.title }) }}</option>}</optgroup>}
      @if (offered().includes('team')) {<optgroup [label]="t('flow.step.team', 'A team')">@for (g of f.picks().access?.teams ?? []; track g.id) {<option [value]="'team:' + g.id" [selected]="s.team === g.id">{{ g.name }}</option>}</optgroup>}
      @if (offered().includes('one')) {<optgroup [label]="t('flow.step.anyone_team', 'Anyone in a team')">@for (g of f.picks().access?.teams ?? []; track g.id) {<option [value]="'team:' + g.id" [selected]="s.team === g.id">{{ g.name }}</option>}</optgroup>}
      <optgroup [label]="t('flow.step.one_person', 'One person')">@for (p of f.people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
    </select></div>
  `,
})
export class FlowWhom {
  readonly at = input.required<FlowStep>();
  readonly kinds = input<Sort[]>(['owner', 'manager', 'person', 'field', 'role', 'team', 'user']);
  readonly label = input('');
  readonly none = input('');
  private readonly api = inject(Api);
  protected readonly t = t;
  protected readonly owner = own().owner?.word() ?? t('flow.step.owner', 'The record’s owner');
  protected readonly offered = computed(() => this.kinds().filter(k => !own().without?.includes('whom ' + k)));
  protected readonly named = computed(() => people(this.api, this.at().spec().object));
}

export function people(api: Api, object: string | undefined): [string, string][] {
  const o = api.object(object ?? ''), of = (name: string | undefined) => (api.object(name ?? '')?.fields ?? []).filter(f => f.lookup === 'user' && !f.is_read_only && !['created_by', 'updated_by'].includes(f.name) && (f.name !== 'owner_id' || own().owner?.on.includes(name!) !== false));
  return [...of(object).filter(f => f.name !== 'owner_id').map(f => [f.name, f.label] as [string, string]),
    ...(o?.fields ?? []).filter(f => f.type === 'lookup' && api.object(f.lookup ?? '')?.kind === 'record').flatMap(f => of(f.lookup).map(p => [`${f.name}.${p.name}`, `${f.label}: ${p.label}`] as [string, string]))];
}
