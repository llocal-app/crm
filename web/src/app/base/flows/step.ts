import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, computed, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field } from '../api';
import { t } from '../i18n';
import { Glyph, Info, Late } from '../marks/marks';
import { FlowSpec, Step } from '../setup/api';
import { FormulaBox } from '../setup/formula';
import { insertable } from '../setup/rules';
import { FlowAct } from './acts';
import { oncePer, own, ownStep } from './kinds';
import { FlowMatch } from './match';
import type { Picks } from './picks';
import type { Row } from './tree';
import { FlowValues } from './values';
import { FlowWhom, people } from './whom';

export type Said = Record<string, { text: string; pos?: number }>;

@Component({
  selector: 'app-flow-step',
  imports: [FlowAct, FlowMatch, FlowValues, FlowWhom, FormulaBox, Glyph, Info, Late, NgComponentOutlet, NgTemplateOutlet, RouterLink],
  host: { class: 'fs' },
  template: `
    <ng-content />
    @let s = step();
    @switch (s.do) {
      @case ('assign') {
        <div class="field"><label [for]="id + 'w'">{{ t('flow.step.to', 'To') }}</label><select [id]="id + 'w'" [class.invalid]="!!bad('')" (change)="toWhom($any($event.target).value)"><option value="">{{ t('in.choose', 'Choose') }}</option>
          <optgroup [label]="t('flow.step.members', 'A team’s members')">@for (g of picks().access?.teams ?? []; track g.id) {<option [value]="'round:' + g.id" [selected]="s.round === g.id">{{ s.round === g.id && s.how === 'fewest' ? t('flow.step.team_fewest', '{team}, fewest open', { team: g.name }) : s.round === g.id && s.how === 'random' ? t('flow.step.team_random', '{team}, at random', { team: g.name }) : t('flow.step.team_turn', '{team}, in turn', { team: g.name }) }}</option>}</optgroup>
          <optgroup [label]="t('flow.step.team_until', 'A team, until someone takes it')">@for (g of picks().access?.teams ?? []; track g.id) {<option [value]="'team:' + g.id" [selected]="s.team === g.id">{{ g.name }}</option>}</optgroup>
          <optgroup [label]="t('flow.step.one_person', 'One person')">@for (p of people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
          <optgroup [label]="t('flow.step.others', 'Others')"><option value="users" [selected]="!!s.users">{{ t('flow.step.several', 'Several people') }}</option><option value="person" [selected]="!!s.person">{{ t('flow.step.who_did', 'Whoever set it off') }}</option>@for (n of named(); track n[0]) {<option [value]="'field:' + n[0]" [selected]="s.field === n[0]">{{ n[1] }}</option>}</optgroup>
        </select></div>
        @if (s.users) {<div class="fs-sk">@for (p of people(); track p.id) {<label class="chip pickc"><input type="checkbox" [checked]="s.users.includes(p.id)" (change)="patch({ users: $any($event.target).checked ? [...s.users, p.id] : without(s.users, p.id) })" />{{ p.name }}</label>}</div>}
        @if (s.round || s.users) {
          <div class="field"><span class="field-label">{{ t('flow.how', 'How') }}@if (fewest(); as how) {<app-info [text]="how.about()" />}</span>
            <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.how', 'How')">
              @for (h of hows; track h[0]) {<button type="button" role="radio" [class.on]="(s.how ?? 'turn') === h[0]" [attr.aria-checked]="(s.how ?? 'turn') === h[0]" (click)="patch({ how: h[0] === 'turn' ? undefined : h[0] })">@if (h[0] === 'turn') {<app-i m="in-turn" [s]="16" />}{{ h[1] }}</button>}
            </div>
          </div>
        }
      }
      @case ('tell') {
        <app-flow-whom [at]="this" [none]="s.slack || s.teams ? t('flow.only_channels', 'Nobody: only the channel') : ''" />
        <div class="field"><label [for]="id + 'm'">{{ t('rules.say', 'Say') }}<app-info [text]="merge" /></label><span class="fs-inp"><textarea #m [id]="id + 'm'" rows="2" [value]="s.message ?? ''" [class.invalid]="!!bad('message')" (input)="patch({ message: m.value })"></textarea><app-flow-values [into]="m" [row]="row()" /></span>@if (bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        @if (picks().slack || picks().teamsChannels?.length) {
          <div class="fs-two">
            @if (picks().slack) {
              <div class="field"><label [for]="id + 'sl'">{{ t('flow.slack_channel', 'Slack channel') }}</label>
                @if (picks().slackChannels?.length) {
                  <select [id]="id + 'sl'" [class.invalid]="!!bad('slack')" [attr.aria-describedby]="id + 'slp'" (change)="toSlack($any($event.target).value)"><option value="">{{ t('flow.none', 'None') }}</option>@for (c of picks().slackChannels; track c.id) {<option [value]="c.id" [selected]="s.slack === c.id">{{ c.is_private ? t('flow.private_channel', '{name} (private)', { name: '# ' + c.name }) : '# ' + c.name }}</option>}</select>
                } @else {
                  <input [id]="id + 'sl'" [placeholder]="t('flow.step.slack_eg', 'C0123ABCD')" [value]="s.slack ?? ''" [class.invalid]="!!bad('slack')" [attr.aria-describedby]="id + 'slp'" (input)="toSlack($any($event.target).value.trim())" />
                }
                <span class="meta fs-slp" [id]="id + 'slp'"><app-i m="internal" [s]="12" />{{ t('flow.private_shows', 'A private channel shows here once the app is invited to it: /invite in the channel.') }}</span>
                @if (bad('slack'); as e) {<app-late>{{ e.text }}</app-late>}
              </div>
            }
            @if (picks().teamsChannels?.length) {
              <div class="field"><label [for]="id + 'tm'">{{ t('flow.teams_channel', 'Teams channel') }}</label><select [id]="id + 'tm'" [class.invalid]="!!bad('teams')" (change)="patch({ teams: +$any($event.target).value || undefined })"><option value="0">{{ t('flow.none', 'None') }}</option>@for (c of picks().teamsChannels; track c.id) {<option [value]="c.id" [selected]="s.teams === c.id">{{ c.name }}</option>}</select>@if (bad('teams'); as e) {<app-late>{{ e.text }}</app-late>}</div>
            }
          </div>
          @if (picks().slack) {<label class="fs-chk"><input type="checkbox" [checked]="!!s.in_slack" [disabled]="!(s.user || s.owner || s.manager || s.team || s.role || s.person || s.field)" (change)="patch({ in_slack: $any($event.target).checked || undefined, once_per: $any($event.target).checked || s.slack ? s.once_per : undefined })" />{{ t('flow.in_slack', 'Tell them in Slack too') }}<app-info [text]="t('flow.in_slack_about', 'Each person named gets the message from the {app}’s app in Slack as well, found there by their email.')" /></label>}
          @if (s.slack || s.in_slack) {
            <div class="field"><span class="field-label" [id]="id + 'op'">{{ t('flow.once_per_label', 'Once per record') }}<app-info [text]="t('flow.once_per_about', 'Slack is told of one record at most once in this time. What would have gone in between is held back, and the alert log says so.')" /></span>
              <div class="seg fs-seg" role="radiogroup" [attr.aria-labelledby]="id + 'op'">@for (o of oncePer(); track o[0]) {<button type="button" role="radio" [attr.aria-checked]="(s.once_per ?? '') === o[0]" [class.on]="(s.once_per ?? '') === o[0]" (click)="patch({ once_per: $any(o[0]) || undefined })">{{ o[1] }}</button>}</div>
              @if (bad('once_per'); as e) {<app-late>{{ e.text }}</app-late>}</div>
          }
        } @else {
          @if (channels) {<a class="meta" routerLink="/setup/connections">{{ t('flow.join_chat', 'To post to Slack or Teams, join them in Connections') }}</a>}
        }
      }
      @case ('branch') {
        <app-formula [inputId]="id + 'b'" [rows]="1" [label]="t('flow.branch_label', 'If')" help="condition" [value]="s.if ?? ''" (valueChange)="patch({ if: $event }); typed.emit($event)" [fields]="fields()" [error]="bad('if')?.text" [pos]="bad('if')?.pos" [ok]="read() === s.if ? t('formula.reads_well', 'Reads well') : ''" />
        <p class="meta fw-else-how">{{ t('flow.branch_how', 'The steps under If it holds run when it does; those under Otherwise when it doesn’t; the rest either way.') }}</p>
      }
      @case ('ask') {
        <app-flow-whom [at]="this" [kinds]="['owner', 'manager', 'one', 'user']" />
        @if (s.manager) {<span class="meta">{{ t('flow.manager_ask', 'A Manager who shares a team with the owner. With none, the run stops there and says so.') }}</span>}
        <div class="field"><label [for]="id + 'm'">{{ t('flow.step.asked', 'What is asked') }}<app-info [text]="t('flow.step.ask_about', 'What the approver reads. Until they answer, the record can’t be changed. {merge}', { merge })" /></label><span class="fs-inp"><textarea #m [id]="id + 'm'" rows="2" [value]="s.message ?? ''" [class.invalid]="!!bad('message')" (input)="patch({ message: m.value })"></textarea><app-flow-values [into]="m" [row]="row()" /></span>@if (bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
      }
      @case ('set') {
        <ng-container *ngTemplateOutlet="vals" />
      }
      @case ('clone') {
        <ng-container *ngTemplateOutlet="vals" />
      }
      @case ('create') {
        <div class="field"><label [for]="id + 'o'">{{ t('flow.step.make', 'Make a') }}</label><select [id]="id + 'o'" [class.invalid]="!!bad('object')" (change)="patch({ object: $any($event.target).value, values: {} })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (o of makeable(); track o.name) {<option [value]="o.name" [selected]="s.object === o.name">{{ o.label }}</option>}</select></div>
        @if (s.object) {<ng-container *ngTemplateOutlet="vals" />}
      }
      @case ('wait') {
        <div class="seg fs-seg" role="radiogroup" [attr.aria-label]="t('flow.verb.wait', 'Wait')">@for (m of waits; track m[0]) {<button type="button" role="radio" [attr.aria-checked]="waitMode(s) === m[0]" [class.on]="waitMode(s) === m[0]" (click)="waitAs(m[0])">{{ m[1] }}</button>}</div>
        @if (s.holds !== undefined) {
          <div class="field"><span class="field-label">{{ t('flow.holds_label', 'Until this holds') }}</span><app-formula [inputId]="id + 'h'" [rows]="1" [label]="t('flow.holds_label', 'Until this holds')" help="condition" [value]="s.holds" (valueChange)="patch({ holds: $event })" [fields]="fields()" [error]="bad('holds')?.text" [pos]="bad('holds')?.pos" /></div>
        }
        @if (s.until === undefined) {
          <div class="fs-row fs-many">
            @if (s.holds !== undefined) {<span class="meta">{{ t('flow.at_most', 'at most') }}</span>}
            <input type="number" min="0" step="1" class="fs-n" [attr.aria-label]="t('composer.how_long', 'How long')" [value]="s.days || s.hours || ''" (input)="patch(s.hours ? { hours: +$any($event.target).value } : { days: +$any($event.target).value })" />
            <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.step.unit', 'Unit')">@for (u of ['days', 'hours']; track u) {<button type="button" role="radio" [attr.aria-checked]="!!s.hours === (u === 'hours')" [class.on]="!!s.hours === (u === 'hours')" (click)="patch(u === 'hours' ? { hours: s.hours || s.days || 1, days: undefined } : { days: s.days || s.hours || 1, hours: undefined })">{{ u === 'days' ? t('flow.step.days', 'days') : t('flow.step.hours', 'hours') }}</button>}</div>
          </div>
          <label class="fs-chk"><input type="checkbox" [checked]="!!s.open_hours" (change)="patch({ open_hours: $any($event.target).checked || undefined })" />{{ t('flow.open_hours', 'Count only open hours') }}<app-info [text]="like.hours()" /></label>
        } @else {
          <app-formula [inputId]="id + 'u'" [rows]="1" [label]="t('flow.step.wait_until', 'Until')" [placeholder]="like.until()" [value]="s.until" (valueChange)="patch({ until: $event })" [fields]="fields()" [error]="bad('until')?.text" [pos]="bad('until')?.pos" />
        }
      }
      @case ('call') {
        <div class="field"><label [for]="id + 'h'">{{ t('flow.step.address', 'Address') }}</label><select [id]="id + 'h'" [class.invalid]="!!bad('webhook')" (change)="patch({ webhook: +$any($event.target).value })"><option value="0">{{ t('in.choose', 'Choose') }}</option>@for (h of picks().webhooks; track h.id) {@if (h.is_active) {<option [value]="h.id" [selected]="s.webhook === h.id">{{ h.name }}</option>}}</select>
          @if (!picks().webhooks.length) {<a class="meta" routerLink="/setup/flows/webhooks">{{ t('flow.step.add_address', 'Add an address first') }}</a>}@if (bad('webhook'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        <div class="fs-row"><select [attr.aria-label]="t('flow.step.method', 'Method')" class="fs-meth" (change)="patch({ method: $any($event.target).value === 'POST' ? undefined : $any($event.target).value })">@for (m of ['POST', 'GET', 'PUT', 'PATCH', 'DELETE']; track m) {<option [value]="m" [selected]="(s.method ?? 'POST') === m">{{ m }}</option>}</select>
          <span class="fs-inp"><input #pa [attr.aria-label]="t('flow.step.path', 'What follows the address')" [placeholder]="pathEg" [value]="s.path ?? ''" [class.invalid]="!!bad('path')" (input)="patch({ path: pa.value || undefined })" /><app-flow-values [into]="pa" [row]="row()" /></span></div>
        @if (s.method !== 'GET') {<div class="field"><label [for]="id + 'm'">{{ t('flow.step.body', 'What is sent') }}<app-info [text]="t('flow.step.body_about', 'JSON. Left empty, it is the record and what changed, signed with the address’s secret.')" /></label><span class="fs-inp"><textarea #cb [id]="id + 'm'" rows="2" [value]="s.message ?? ''" [class.invalid]="!!bad('message')" (input)="patch({ message: cb.value })"></textarea><app-flow-values [into]="cb" [row]="row()" /></span>@if (bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>}
        <label class="fs-chk"><input type="checkbox" [checked]="!!s.answer" (change)="patch({ answer: $any($event.target).checked || undefined })" />{{ t('flow.step.answer', 'Wait for its answer') }}<app-info [text]="t('flow.step.answer_about', 'Later steps read it as {answer}. If the call fails, the run stops there; otherwise it goes on and the call is tried again by itself.', { answer })" /></label>
      }
      @default {@if (own(); as o) {<ng-container *ngComponentOutlet="o.part; inputs: { at: this }" />} @else {<app-flow-act [at]="this" />}}
    }
    @if (s.if !== undefined && s.do !== 'branch') {
      <div class="field"><label [for]="id + 'if'">{{ t('flow.step.only_if', 'Only if') }}</label><app-formula [inputId]="id + 'if'" [rows]="1" help="condition" [value]="s.if" (valueChange)="patch({ if: $event }); typed.emit($event)" [fields]="fields()" [error]="bad('if')?.text" [pos]="bad('if')?.pos" [ok]="read() === s.if ? t('formula.reads_well', 'Reads well') : ''" /></div>
    }
    @if (s.match) {<app-flow-match [object]="spec().object" [all]="s.match" (changed)="patch({ match: $event.length ? $event : undefined })" />}
    @for (e of wrong(); track e) {<app-late>{{ e }}</app-late>}
    @if (bad(''); as e) {<app-late>{{ e.text }}</app-late>}
    <div class="fs-f">
      @if (s.if === undefined && spec().object && s.do !== 'branch') {<button type="button" class="btn quiet sm" (click)="patch({ if: '', match: s.match ?? [] })"><app-i m="if" [s]="16" />{{ t('flow.step.only_if', 'Only if') }}</button>}
      @if (ons().length > 1) {<div class="seg fs-seg" role="radiogroup" [attr.aria-label]="t('flow.step.after_answer', 'Runs after the answer')">@for (a of ons(); track a[0]) {<button type="button" role="radio" [attr.aria-checked]="(s.on ?? '') === a[0]" [class.on]="(s.on ?? '') === a[0]" (click)="patch({ on: a[0] || undefined })">{{ a[1] }}</button>}</div>}
      <span class="grow"></span>
      <button type="button" class="btn quiet sm" (click)="removed.emit()"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button>
    </div>
    <ng-template #vals>
      <div class="field"><span class="field-label">{{ s.do === 'set' ? t('flow.verb.set', 'Set') : t('flow.step.with', 'With') }}<app-info [text]="t('flow.step.formula_about', 'A value that starts with = is a formula on the record: =TODAY() + 2.')" /></span>
        <ul class="fs-v">
          @for (v of values(); track v[0]; let i = $index) {
            <li><select [attr.aria-label]="t('flow.step.field_n', 'Field {n}', { n: i + 1 })" (change)="rename(v[0], $any($event.target).value)">@for (f of settable(); track f.name) {@if (f.name === v[0] || !taken(f.name)) {<option [value]="f.name" [selected]="f.name === v[0]">{{ f.label }}</option>}}</select>
              @if (options(v[0]); as c) {
                <select [attr.aria-label]="t('flow.step.value_of', 'Value of {field}', { field: v[0] })" (change)="value(v[0], $any($event.target).value)">@for (x of c; track x[0]) {<option [value]="x[0]" [selected]="shown(v[0], v[1]) === x[0]">{{ x[1] }}</option>}</select>
              } @else {
                <input [attr.aria-label]="t('flow.step.value_of', 'Value of {field}', { field: v[0] })" [placeholder]="t('flow.step.value_eg', 'A value, or =a formula')" [value]="shown(v[0], v[1])" [class.invalid]="!!bad('values.' + v[0])" (input)="value(v[0], $any($event.target).value)" />
              }
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.step.drop', 'Drop {field}', { field: v[0] })" (click)="rename(v[0], '')"><app-i m="close" [s]="14" [b]="true" /></button>
              @if (bad('values.' + v[0]); as e) {<app-late>{{ e.text }}</app-late>}
            </li>
          }
          @if (free().length) {<li><button type="button" class="btn quiet sm" (click)="value(free()[0].name, '')"><app-i m="add" [s]="14" [b]="true" />{{ t('in.add_field', 'Field') }}</button>@if (bad('values'); as e) {<app-late>{{ e.text }}</app-late>}</li>}
        </ul>
      </div>
    </ng-template>
  `,
})
export class FlowStep {
  readonly step = input.required<Step>();
  readonly spec = input.required<FlowSpec>();
  readonly picks = input.required<Picks>();
  readonly row = input<Row>();
  readonly said = input<Said>({});
  readonly read = input('');
  readonly after = input<{ ask: boolean; branch: boolean }>({ ask: false, branch: false });
  readonly stepChange = output<Step>();
  readonly removed = output();
  readonly typed = output<string>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly channels = own().channels;
  protected readonly oncePer = oncePer;
  readonly id = 'fs' + Math.random().toString(36).slice(2, 7);
  protected readonly like = own().words;
  protected readonly own = computed(() => ownStep(this.step().do));
  protected readonly fewest = computed(() => (own().fewest?.on.includes(this.spec().object ?? '') ? own().fewest : undefined));
  protected readonly waits: [string, string][] = [['for', t('flow.step.wait_for', 'For')], ['until', t('flow.step.wait_until', 'Until')], ['holds', t('flow.until_it_holds', 'Until it holds')]];
  protected readonly ons = computed<[string, string][]>(() => [['', t('flow.either_way', 'Either way')],
    ...(this.after().ask ? [['approved', t('flow.if_approved', 'If approved')], ['rejected', t('flow.if_rejected', 'If rejected')]] as [string, string][] : []),
    ...(this.after().branch && this.step().do !== 'branch' ? [['yes', t('flow.if_yes', 'If it holds')], ['no', t('flow.if_no', 'Otherwise')]] as [string, string][] : [])]);
  protected waitMode(s: Step) { return s.holds !== undefined ? 'holds' : s.until !== undefined ? 'until' : 'for'; }
  protected waitAs(mode: string) {
    const s = this.step(), long = s.days || s.hours ? { days: s.days, hours: s.hours } : { days: 1, hours: undefined };
    this.patch(mode === 'until' ? { until: s.until ?? '', holds: undefined, days: undefined, hours: undefined, open_hours: undefined } : mode === 'holds' ? { holds: s.holds ?? '', until: undefined, ...long } : { holds: undefined, until: undefined, ...long });
  }
  readonly merge = t('flow.step.merge', 'A field of the record goes in between double braces: {fields}.', { fields: own().words.merge() });

  protected readonly answer = '{{answer.body}}';
  protected readonly pathEg = '/orders?id={{id}}';
  protected readonly hows: ['turn' | 'fewest' | 'random', string][] = [['turn', t('flow.in_turn', 'In turn')], ['fewest', t('flow.fewest', 'Fewest open')], ['random', t('flow.at_random', 'At random')]];
  protected readonly named = computed(() => people(this.api, this.spec().object));
  protected readonly wrong = computed(() => Object.entries(this.said()).filter(([k]) => k.startsWith('match')).map(([, e]) => e.text));
  protected without(all: number[], id: number) { return all.filter(x => x !== id); }

  readonly people = computed(() => (this.picks().access?.people ?? []).filter(p => !p.gone_at));
  readonly fields = computed(() => (this.api.object(this.spec().object ?? '') ? insertable(this.api.object(this.spec().object!)!) : []));
  protected readonly makeable = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.may.create));
  private readonly into = computed(() => this.api.object((this.step().do === 'create' ? this.step().object : this.spec().object) ?? ''));
  protected readonly settable = computed(() => (this.into()?.fields ?? []).filter(f => !f.is_read_only && !['formula', 'rollup', 'auto_number', 'stage'].includes(f.type)));
  protected readonly values = computed(() => Object.entries(this.step().values ?? {}));
  protected readonly free = computed(() => this.settable().filter(f => !this.taken(f.name)));

  readonly choices = computed(() => this.picks().own[this.step().do] ?? []);
  bad(part: string) { return this.said()[part]; }
  patch(p: Partial<Step>) { this.stepChange.emit({ ...this.step(), ...p }); }
  protected toSlack(id: string) {
    const c = this.picks().slackChannels?.find(x => x.id === id);
    this.patch({ slack: id || undefined, slack_name: c?.name, slack_private: c?.is_private || undefined, ...(id || this.step().in_slack ? {} : { once_per: undefined }) });
  }
  toWhom(v: string) {
    const [k, id] = v.split(':');
    this.patch({ owner: k === 'owner' || undefined, manager: k === 'manager' || undefined, user: k === 'user' ? +id : undefined, team: k === 'team' ? +id : undefined, round: k === 'round' ? +id : undefined, role: k === 'role' ? id : undefined,
      person: k === 'person' || undefined, field: k === 'field' ? id : undefined, users: k === 'users' ? this.step().users ?? [] : undefined, how: k === 'round' || k === 'users' ? this.step().how : undefined });
  }

  protected taken(name: string) { return name in (this.step().values ?? {}); }
  private field(name: string): Field | undefined { return this.into()?.fields.find(f => f.name === name); }
  protected options(name: string): [string, string][] | undefined {
    const f = this.field(name);
    if (f?.type === 'checkbox') return [['true', t('common.yes', 'Yes')], ['false', t('common.no', 'No')]];
    return f?.values?.length ? [['', t('in.choose', 'Choose')], ...f.values.filter(v => v.is_active).map(v => [v.value, v.label] as [string, string])] : undefined;
  }
  protected shown(name: string, v: unknown): string {
    const f = this.field(name);
    return typeof v === 'number' && f && this.api.kind(f) === 'currency' ? String(this.api.fromMinor(v)) : String(v ?? '');
  }
  protected value(name: string, text: string) {
    const f = this.field(name), kind = f ? this.api.kind(f) : '';
    const v: unknown = text.startsWith('=') || text === '' ? text : f?.type === 'checkbox' ? text === 'true' : kind === 'currency' && !isNaN(+text) ? this.api.toMinor(+text) : ['number', 'percent'].includes(kind) && !isNaN(+text) ? +text : text;
    this.patch({ values: { ...this.step().values, [name]: v } });
  }
  protected rename(from: string, to: string) {
    this.patch({ values: Object.fromEntries(this.values().flatMap(([k, v]) => (k !== from ? [[k, v]] : to ? [[to, '']] : []))) });
  }
}
