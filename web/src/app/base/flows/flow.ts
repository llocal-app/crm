import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Hold } from '../marks/hold';
import { Api, Field, Hit, refusal } from '../api';
import { dayTime, list, since, span, when } from '../format';
import { Lookup } from '../form/input';
import { Add, Count, Glyph, Info, Late, Tile } from '../marks/marks';
import { RunDot, RunMark } from '../marks/marks-setup';
import { Pop } from '../marks/pop';
import { AccessSettings, Checked, Done, Flow, FlowSpec, FlowVersion, Run, SetupApi, SlackChannel, Step, WebForm, Webhook, runDots } from '../setup/api';
import { SkillType, Support } from '../../crm/support';
import { Names, Word, Words, activities, article, condition, does, hour, kind, kinds, metrics, oncePer, runsFor, slackName, triggers, when as whenWords } from './words';
import { MailApi, Sequence } from '../../mail-api';
import { Condition } from './condition';
import { FormulaBox, exampleOf, token } from '../setup/formula';
import { parts, slot, t } from '../i18n';
import { insertable } from '../setup/rules';
import { Toasts, quote } from '../../ui';

/** What the pickers of a flow's forms choose from. */
export interface Picks {
  access?: AccessSettings; templates: { id: number; name: string; object?: string }[]; webhooks: Webhook[]; forms: WebForm[]; skills?: SkillType[];
  /** What a Tell may post to and an Enrol enrols in: Slack once it is joined, its channels, the Teams channels, the sequences. */
  sequences?: Sequence[]; slack?: boolean; slackChannels?: SlackChannel[]; teamsChannels?: { id: number; name: string }[];
}
/** What the server said about one part of a flow: its sentence, and the character it is about. */
export type Said = Record<string, { text: string; pos?: number }>;

/** The small form a step's sentence opens into: what its kind asks for, then Only if, which answer it runs on, and Remove. */
@Component({
  selector: 'app-flow-step',
  imports: [FormulaBox, Glyph, Info, Late, NgTemplateOutlet, RouterLink],
  host: { class: 'fs' },
  template: `
    @let s = step();
    @switch (s.do) {
      @case ('assign') {
        <div class="field"><label [for]="id + 'w'">To</label><select [id]="id + 'w'" [class.invalid]="!!bad('')" (change)="toWhom($any($event.target).value)"><option value="">Choose</option>
          <optgroup [label]="spec().object === 'case' ? 'A team’s members' : 'A team’s members, in turn'">@for (t of picks().access?.teams ?? []; track t.id) {<option [value]="'round:' + t.id" [selected]="s.round === t.id">{{ t.name }}, {{ s.round === t.id && s.how === 'fewest' ? 'fewest open' : 'in turn' }}</option>}</optgroup>
          <optgroup label="A team, until someone takes it">@for (t of picks().access?.teams ?? []; track t.id) {<option [value]="'team:' + t.id" [selected]="s.team === t.id">{{ t.name }}</option>}</optgroup>
          <optgroup label="One person">@for (p of people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
        </select></div>
        <!-- A case given out in a team: in turn, or to whoever has fewest open, of those who can take it now. -->
        @if (s.round && spec().object === 'case') {
          <div class="field"><span class="field-label">{{ t('flow.how', 'How') }}<app-info [text]="t('flow.how_about', 'Only people of the team who are here, hold every skill the case needs and are under their most open cases at once take part. With nobody, the case waits in the team’s queue, saying what for, and goes to the first who can take it.')" /></span>
            <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.how', 'How')">
              <button type="button" role="radio" [class.on]="s.how !== 'fewest'" [attr.aria-checked]="s.how !== 'fewest'" (click)="patch({ how: undefined })"><app-i m="in-turn" [s]="16" />{{ t('flow.in_turn', 'In turn') }}</button>
              <button type="button" role="radio" [class.on]="s.how === 'fewest'" [attr.aria-checked]="s.how === 'fewest'" (click)="patch({ how: 'fewest' })">{{ t('flow.fewest', 'Fewest open') }}</button>
            </div>
          </div>
        }
      }
      @case ('skills') {
        <div class="field"><span class="field-label">{{ t('flow.skills', 'Skills it needs') }}<app-info [text]="t('flow.skills_about', 'Added to what the case already needs: whoever takes it holds every one. Setup’s Skills makes them.')" /></span>
          <div class="fs-sk">
            @for (k of picks().skills ?? []; track k.id) {@for (x of k.skills; track x.id) {@if (x.is_active || s.skills?.includes(x.id)) {
              <label class="chip pickc"><input type="checkbox" [checked]="!!s.skills?.includes(x.id)" (change)="patch({ skills: $any($event.target).checked ? [...(s.skills ?? []), x.id] : (s.skills ?? []).filter(y => y !== x.id) })" />{{ x.name }}<span class="meta">{{ k.name }}</span></label>
            }}} @empty {<a class="meta" routerLink="/setup/skills">{{ t('flow.make_skills', 'Make skills first') }}</a>}
          </div>@if (bad('skills'); as e) {<app-late>{{ e.text }}</app-late>}</div>
      }
      @case ('tell') {
        <div class="field"><label [for]="id + 'w'">Whom</label><select [id]="id + 'w'" [class.invalid]="!!bad('')" (change)="toWhom($any($event.target).value)"><option value="">{{ s.slack || s.teams ? t('flow.only_channels', 'Nobody: only the channel') : 'Choose' }}</option>
          <option value="owner" [selected]="!!s.owner">The record’s owner</option>
          <option value="manager" [selected]="!!s.manager">{{ t('flow.owners_manager', 'The owner’s manager') }}</option>
          <optgroup label="Everyone who holds a role">@for (r of picks().access?.roles ?? []; track r.name) {<option [value]="'role:' + r.name" [selected]="s.role === r.name">Every {{ r.title }}</option>}</optgroup>
          <optgroup label="A team">@for (t of picks().access?.teams ?? []; track t.id) {<option [value]="'team:' + t.id" [selected]="s.team === t.id">{{ t.name }}</option>}</optgroup>
          <optgroup label="One person">@for (p of people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
        </select></div>
        <div class="field"><label [for]="id + 'm'">Say<app-info [text]="merge" /></label><textarea [id]="id + 'm'" rows="2" [value]="s.message ?? ''" [class.invalid]="!!bad('message')" (input)="patch({ message: $any($event.target).value })"></textarea>@if (bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        <!-- Where else it posts: Slack and Teams, once joined in Connections. -->
        @if (picks().slack || picks().teamsChannels?.length) {
          <div class="fs-two">
            @if (picks().slack) {
              <div class="field"><label [for]="id + 'sl'">{{ t('flow.slack_channel', 'Slack channel') }}</label>
                @if (picks().slackChannels?.length) {
                  <select [id]="id + 'sl'" [class.invalid]="!!bad('slack')" [attr.aria-describedby]="id + 'slp'" (change)="toSlack($any($event.target).value)"><option value="">{{ t('flow.none', 'None') }}</option>@for (c of picks().slackChannels; track c.id) {<option [value]="c.id" [selected]="s.slack === c.id">{{ c.is_private ? t('flow.private_channel', '{name} (private)', { name: '# ' + c.name }) : '# ' + c.name }}</option>}</select>
                } @else {
                  <input [id]="id + 'sl'" placeholder="C0123ABCD" [value]="s.slack ?? ''" [class.invalid]="!!bad('slack')" [attr.aria-describedby]="id + 'slp'" (input)="toSlack($any($event.target).value.trim())" />
                }
                <span class="meta fs-slp" [id]="id + 'slp'"><app-i m="internal" [s]="12" />{{ t('flow.private_shows', 'A private channel shows here once the app is invited to it: /invite in the channel.') }}</span>
                @if (bad('slack'); as e) {<app-late>{{ e.text }}</app-late>}
              </div>
            }
            @if (picks().teamsChannels?.length) {
              <div class="field"><label [for]="id + 'tm'">{{ t('flow.teams_channel', 'Teams channel') }}</label><select [id]="id + 'tm'" [class.invalid]="!!bad('teams')" (change)="patch({ teams: +$any($event.target).value || undefined })"><option value="0">{{ t('flow.none', 'None') }}</option>@for (c of picks().teamsChannels; track c.id) {<option [value]="c.id" [selected]="s.teams === c.id">{{ c.name }}</option>}</select>@if (bad('teams'); as e) {<app-late>{{ e.text }}</app-late>}</div>
            }
          </div>
          @if (picks().slack) {<label class="fs-chk"><input type="checkbox" [checked]="!!s.in_slack" [disabled]="!(s.user || s.owner || s.manager || s.team || s.role)" (change)="patch({ in_slack: $any($event.target).checked || undefined, once_per: $any($event.target).checked || s.slack ? s.once_per : undefined })" />{{ t('flow.in_slack', 'Tell them in Slack too') }}<app-info [text]="t('flow.in_slack_about', 'Each person named gets the message from the CRM’s app in Slack as well, found there by their email.')" /></label>}
          <!-- Posting to Slack: one record is told of at most once in a while, the rest held back in the alert log. -->
          @if (s.slack || s.in_slack) {
            <div class="field"><span class="field-label" [id]="id + 'op'">{{ t('flow.once_per_label', 'Once per record') }}<app-info [text]="t('flow.once_per_about', 'Slack is told of one record at most once in this time. What would have gone in between is held back, and the alert log says so.')" /></span>
              <div class="seg fs-seg" role="radiogroup" [attr.aria-labelledby]="id + 'op'">@for (o of oncePer(); track o[0]) {<button type="button" role="radio" [attr.aria-checked]="(s.once_per ?? '') === o[0]" [class.on]="(s.once_per ?? '') === o[0]" (click)="patch({ once_per: $any(o[0]) || undefined })">{{ o[1] }}</button>}</div>
              @if (bad('once_per'); as e) {<app-late>{{ e.text }}</app-late>}</div>
          }
        } @else {
          <a class="meta" routerLink="/setup/connections">{{ t('flow.join_chat', 'To post to Slack or Teams, join them in Connections') }}</a>
        }
      }
      @case ('enrol') {
        <div class="field"><label [for]="id + 'sq'">{{ t('flow.sequence', 'Sequence') }}<app-info [text]="t('flow.enrol_about', 'The lead or contact is enrolled from its owner’s mailbox. Someone who opted out of mail, or has no address, is passed over.')" /></label>
          <select [id]="id + 'sq'" [class.invalid]="!!bad('sequence')" (change)="patch({ sequence: +$any($event.target).value || undefined })"><option value="0">Choose</option>@for (q of picks().sequences ?? []; track q.id) {@if (q.is_active || q.id === s.sequence) {<option [value]="q.id" [selected]="s.sequence === q.id">{{ q.name }}</option>}}</select>
          @if (!(picks().sequences ?? []).length) {<a class="meta" routerLink="/sequences">{{ t('flow.make_sequence', 'Make a sequence first') }}</a>}@if (bad('sequence'); as e) {<app-late>{{ e.text }}</app-late>}</div>
      }
      @case ('branch') {
        <app-formula [inputId]="id + 'b'" [rows]="1" [label]="t('flow.branch_label', 'If')" help="condition" [value]="s.if ?? ''" (valueChange)="patch({ if: $event }); typed.emit($event)" [fields]="fields()" [error]="bad('if')?.text" [pos]="bad('if')?.pos" [ok]="read() === s.if ? 'Reads well' : ''" />
        <p class="meta fw-else-how">{{ t('flow.branch_how', 'The steps under If it holds run when it does; those under Otherwise when it doesn’t; the rest either way.') }}</p>
      }
      @case ('ask') {
        <div class="field"><label [for]="id + 'w'">Whom</label><select [id]="id + 'w'" [class.invalid]="!!bad('')" (change)="toWhom($any($event.target).value)"><option value="">Choose</option>
          <option value="owner" [selected]="!!s.owner">The record’s owner</option>
          <option value="manager" [selected]="!!s.manager">{{ t('flow.owners_manager', 'The owner’s manager') }}</option>
          <optgroup label="Anyone in a team">@for (t of picks().access?.teams ?? []; track t.id) {<option [value]="'team:' + t.id" [selected]="s.team === t.id">{{ t.name }}</option>}</optgroup>
          <optgroup label="One person">@for (p of people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
        </select></div>
        @if (s.manager) {<span class="meta">{{ t('flow.manager_ask', 'A Manager who shares a team with the owner. With none, the run stops there and says so.') }}</span>}
        <div class="field"><label [for]="id + 'm'">What is asked<app-info [text]="'What the approver reads. Until they answer, the record can’t be changed. ' + merge" /></label><textarea [id]="id + 'm'" rows="2" [value]="s.message ?? ''" [class.invalid]="!!bad('message')" (input)="patch({ message: $any($event.target).value })"></textarea>@if (bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
      }
      @case ('task') {
        <div class="field"><label [for]="id + 'm'">Subject<app-info [text]="merge" /></label><input [id]="id + 'm'" [value]="s.message ?? ''" [placeholder]="taskEg" [class.invalid]="!!bad('message')" (input)="patch({ message: $any($event.target).value })" />@if (bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        <div class="field"><label [for]="id + 'w'">For</label><select [id]="id + 'w'" [class.invalid]="!!bad('')" (change)="toWhom($any($event.target).value)">
          <option value="owner" [selected]="!!s.owner">The record’s owner</option>
          <option value="manager" [selected]="!!s.manager">The owner’s manager</option>
          <optgroup label="One person">@for (p of people(); track p.id) {<option [value]="'user:' + p.id" [selected]="s.user === p.id">{{ p.name }}</option>}</optgroup>
          <optgroup label="A team’s members, in turn">@for (t of picks().access?.teams ?? []; track t.id) {<option [value]="'round:' + t.id" [selected]="s.round === t.id">{{ t.name }}, in turn</option>}</optgroup>
        </select>@if (s.manager) {<span class="meta">A Manager who shares a team with the owner; the owner, if none does.</span>}</div>
        <div class="field"><label [for]="id + 'd'">Due, days after it is made</label><input [id]="id + 'd'" type="number" min="0" max="366" step="1" class="fs-n" [value]="s.days ?? 0" [class.invalid]="!!bad('days')" (input)="patch({ days: +$any($event.target).value || undefined })" />@if (bad('days'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        <p class="fs-tie"><app-i m="link" [s]="16" />Tied to the {{ (api.object(spec().object ?? '')?.label ?? 'record').toLowerCase() }} that started the flow: it shows on its page.</p>
      }
      @case ('set') {
        <ng-container *ngTemplateOutlet="vals" />
      }
      @case ('create') {
        <div class="field"><label [for]="id + 'o'">Make a</label><select [id]="id + 'o'" [class.invalid]="!!bad('object')" (change)="patch({ object: $any($event.target).value, values: {} })"><option value="">Choose</option>@for (o of makeable(); track o.name) {<option [value]="o.name" [selected]="s.object === o.name">{{ o.label }}</option>}</select></div>
        @if (s.object) {<ng-container *ngTemplateOutlet="vals" />}
      }
      @case ('mail') {
        <div class="field"><label [for]="id + 't'">Email</label><select [id]="id + 't'" [class.invalid]="!!bad('template')" (change)="patch({ template: +$any($event.target).value })"><option value="0">Choose</option>@for (t of picks().templates; track t.id) {<option [value]="t.id" [selected]="s.template === t.id">{{ t.name }}</option>}</select>@if (bad('template'); as e) {<app-late>{{ e.text }}</app-late>}
          <a class="btn quiet sm fl-tpl" routerLink="/templates" [queryParams]="s.template ? { id: s.template } : { new: 1 }">{{ s.template ? 'Edit this template' : 'Write a template' }}</a></div>
        <div class="field"><label [for]="id + 'to'">To<app-info text="A formula that gives the address, like Contact.Email. Left empty, it is the record’s own Email." /></label><app-formula [inputId]="id + 'to'" [rows]="1" placeholder="Email" [value]="s.to ?? ''" (valueChange)="patch({ to: $event })" [fields]="fields()" [error]="bad('to')?.text" [pos]="bad('to')?.pos" /></div>
      }
      @case ('wait') {
        <div class="seg fs-seg" role="radiogroup" aria-label="Wait">@for (m of waits; track m[0]) {<button type="button" role="radio" [attr.aria-checked]="waitMode(s) === m[0]" [class.on]="waitMode(s) === m[0]" (click)="waitAs(m[0])">{{ m[1] }}</button>}</div>
        @if (s.holds !== undefined) {
          <div class="field"><span class="field-label">{{ t('flow.holds_label', 'Until this holds') }}</span><app-formula [inputId]="id + 'h'" [rows]="1" [label]="t('flow.holds_label', 'Until this holds')" help="condition" [value]="s.holds" (valueChange)="patch({ holds: $event })" [fields]="fields()" [error]="bad('holds')?.text" [pos]="bad('holds')?.pos" /></div>
        }
        @if (s.until === undefined) {
          <div class="fs-row fs-many">
            @if (s.holds !== undefined) {<span class="meta">{{ t('flow.at_most', 'at most') }}</span>}
            <input type="number" min="0" step="1" class="fs-n" aria-label="How long" [value]="s.days || s.hours || ''" (input)="patch(s.hours ? { hours: +$any($event.target).value } : { days: +$any($event.target).value })" />
            <div class="seg" role="radiogroup" aria-label="Unit">@for (u of ['days', 'hours']; track u) {<button type="button" role="radio" [attr.aria-checked]="!!s.hours === (u === 'hours')" [class.on]="!!s.hours === (u === 'hours')" (click)="patch(u === 'hours' ? { hours: s.hours || s.days || 1, days: undefined } : { days: s.days || s.hours || 1, hours: undefined })">{{ u }}</button>}</div>
          </div>
          <label class="fs-chk"><input type="checkbox" [checked]="!!s.open_hours" (change)="patch({ open_hours: $any($event.target).checked || undefined })" />{{ t('flow.open_hours', 'Count only open hours') }}<app-info [text]="t('flow.open_hours_about', 'Business hours: the case’s, or the company’s. An hour is an open hour; a day is an open day, to the same time of day.')" /></label>
        } @else {
          <app-formula [inputId]="id + 'u'" [rows]="1" label="Until" placeholder="CloseDate - 7" [value]="s.until" (valueChange)="patch({ until: $event })" [fields]="fields()" [error]="bad('until')?.text" [pos]="bad('until')?.pos" />
        }
      }
      @case ('call') {
        <div class="field"><label [for]="id + 'h'">Address</label><select [id]="id + 'h'" [class.invalid]="!!bad('webhook')" (change)="patch({ webhook: +$any($event.target).value })"><option value="0">Choose</option>@for (h of picks().webhooks; track h.id) {@if (h.is_active) {<option [value]="h.id" [selected]="s.webhook === h.id">{{ h.name }}</option>}}</select>
          @if (!picks().webhooks.length) {<a class="meta" routerLink="/setup/flows/webhooks">Add an address first</a>}@if (bad('webhook'); as e) {<app-late>{{ e.text }}</app-late>}</div>
      }
    }
    @if (s.if !== undefined && s.do !== 'branch') {
      <div class="field"><label [for]="id + 'if'">Only if</label><app-formula [inputId]="id + 'if'" [rows]="1" help="condition" [value]="s.if" (valueChange)="patch({ if: $event }); typed.emit($event)" [fields]="fields()" [error]="bad('if')?.text" [pos]="bad('if')?.pos" [ok]="read() === s.if ? 'Reads well' : ''" /></div>
    }
    @if (bad(''); as e) {<app-late>{{ e.text }}</app-late>}
    <div class="fs-f">
      @if (s.if === undefined && spec().object && s.do !== 'branch') {<button type="button" class="btn quiet sm" (click)="patch({ if: '' })"><app-i m="if" [s]="16" />Only if</button>}
      @if (ons().length > 1) {<div class="seg fs-seg" role="radiogroup" aria-label="Runs after the answer">@for (a of ons(); track a[0]) {<button type="button" role="radio" [attr.aria-checked]="(s.on ?? '') === a[0]" [class.on]="(s.on ?? '') === a[0]" (click)="patch({ on: a[0] || undefined })">{{ a[1] }}</button>}</div>}
      <span class="grow"></span>
      <button type="button" class="btn quiet sm" (click)="removed.emit()"><app-i m="delete" [s]="16" />Remove</button>
    </div>
    <ng-template #vals>
      <div class="field"><span class="field-label">{{ s.do === 'set' ? 'Set' : 'With' }}<app-info text="A value that starts with = is a formula on the record: =TODAY() + 2." /></span>
        <ul class="fs-v">
          @for (v of values(); track v[0]; let i = $index) {
            <li><select [attr.aria-label]="'Field ' + (i + 1)" (change)="rename(v[0], $any($event.target).value)">@for (f of settable(); track f.name) {@if (f.name === v[0] || !taken(f.name)) {<option [value]="f.name" [selected]="f.name === v[0]">{{ f.label }}</option>}}</select>
              @if (choices(v[0]); as c) {
                <select [attr.aria-label]="'Value of ' + v[0]" (change)="value(v[0], $any($event.target).value)">@for (x of c; track x[0]) {<option [value]="x[0]" [selected]="shown(v[0], v[1]) === x[0]">{{ x[1] }}</option>}</select>
              } @else {
                <input [attr.aria-label]="'Value of ' + v[0]" placeholder="A value, or =a formula" [value]="shown(v[0], v[1])" [class.invalid]="!!bad('values.' + v[0])" (input)="value(v[0], $any($event.target).value)" />
              }
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Drop ' + v[0]" (click)="rename(v[0], '')"><app-i m="close" [s]="14" [b]="true" /></button>
              @if (bad('values.' + v[0]); as e) {<app-late>{{ e.text }}</app-late>}
            </li>
          }
          @if (free().length) {<li><button type="button" class="btn quiet sm" (click)="value(free()[0].name, '')"><app-i m="add" [s]="14" [b]="true" />Field</button>@if (bad('values'); as e) {<app-late>{{ e.text }}</app-late>}</li>}
        </ul>
      </div>
    </ng-template>
  `,
})
export class FlowStep {
  readonly step = input.required<Step>();
  readonly spec = input.required<FlowSpec>();
  readonly picks = input.required<Picks>();
  /** What the server said of this step, by its part ('' for the step itself). */
  readonly said = input<Said>({});
  /** Its Only if as the server last read it without complaint. */
  readonly read = input('');
  /** What comes before it that it may run on one way of: an Ask's answer, an If's two sides. */
  readonly after = input<{ ask: boolean; branch: boolean }>({ ask: false, branch: false });
  readonly stepChange = output<Step>();
  readonly removed = output();
  /** Its Only if, as it is typed: read by the server. */
  readonly typed = output<string>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly oncePer = oncePer;
  protected readonly id = 'fs' + Math.random().toString(36).slice(2, 7);
  protected readonly taskEg = 'Call about {{Name}}';
  protected readonly waits: [string, string][] = [['for', 'For'], ['until', 'Until'], ['holds', t('flow.until_it_holds', 'Until it holds')]];
  /** The ways it may run: either way, on an Ask's answer, on a side of an If (never an If's own, one level only). */
  protected readonly ons = computed<[string, string][]>(() => [['', t('flow.either_way', 'Either way')],
    ...(this.after().ask ? [['approved', 'If approved'], ['rejected', 'If rejected']] as [string, string][] : []),
    ...(this.after().branch && this.step().do !== 'branch' ? [['yes', t('flow.if_yes', 'If it holds')], ['no', t('flow.if_no', 'Otherwise')]] as [string, string][] : [])]);
  protected waitMode(s: Step) { return s.holds !== undefined ? 'holds' : s.until !== undefined ? 'until' : 'for'; }
  protected waitAs(mode: string) {
    const s = this.step(), long = s.days || s.hours ? { days: s.days, hours: s.hours } : { days: 1, hours: undefined };
    this.patch(mode === 'until' ? { until: s.until ?? '', holds: undefined, days: undefined, hours: undefined, open_hours: undefined } : mode === 'holds' ? { holds: s.holds ?? '', until: undefined, ...long } : { holds: undefined, until: undefined, ...long });
  }
  protected readonly merge = 'A field of the record goes in between double braces: {{Name}} or {{Account.Name}}.';

  protected readonly people = computed(() => (this.picks().access?.people ?? []).filter(p => !p.gone_at));
  protected readonly fields = computed(() => (this.api.object(this.spec().object ?? '') ? insertable(this.api.object(this.spec().object!)!) : []));
  protected readonly makeable = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.may.create));
  /** The object a set changes or a create makes, and its fields that can be given a value. */
  private readonly into = computed(() => this.api.object((this.step().do === 'create' ? this.step().object : this.spec().object) ?? ''));
  protected readonly settable = computed(() => (this.into()?.fields ?? []).filter(f => !f.is_read_only && !['formula', 'rollup', 'auto_number', 'stage'].includes(f.type)));
  protected readonly values = computed(() => Object.entries(this.step().values ?? {}));
  protected readonly free = computed(() => this.settable().filter(f => !this.taken(f.name)));

  protected bad(part: string) { return this.said()[part]; }
  protected patch(p: Partial<Step>) { this.stepChange.emit({ ...this.step(), ...p }); }
  /** A Slack channel, kept with its name and whether it is private, or none: with neither it nor the people told in Slack, Once per record goes too. */
  protected toSlack(id: string) {
    const c = this.picks().slackChannels?.find(x => x.id === id);
    this.patch({ slack: id || undefined, slack_name: c?.name, slack_private: c?.is_private || undefined, ...(id || this.step().in_slack ? {} : { once_per: undefined }) });
  }
  protected toWhom(v: string) {
    const [k, id] = v.split(':');
    this.patch({ owner: k === 'owner' || undefined, manager: k === 'manager' || undefined, user: k === 'user' ? +id : undefined, team: k === 'team' ? +id : undefined, round: k === 'round' ? +id : undefined, role: k === 'role' ? id : undefined, how: k === 'round' ? this.step().how : undefined });
  }

  protected taken(name: string) { return name in (this.step().values ?? {}); }
  private field(name: string): Field | undefined { return this.into()?.fields.find(f => f.name === name); }
  /** A picklist's values, or yes and no: picked, never typed. */
  protected choices(name: string): [string, string][] | undefined {
    const f = this.field(name);
    if (f?.type === 'checkbox') return [['true', 'Yes'], ['false', 'No']];
    return f?.values?.length ? [['', 'Choose'], ...f.values.filter(v => v.is_active).map(v => [v.value, v.label] as [string, string])] : undefined;
  }
  /** A value as it is typed: money in whole units, a formula with its =. */
  protected shown(name: string, v: unknown): string {
    const f = this.field(name);
    return typeof v === 'number' && f && this.api.kind(f) === 'currency' ? String(this.api.fromMinor(v)) : String(v ?? '');
  }
  protected value(name: string, text: string) {
    const f = this.field(name), kind = f ? this.api.kind(f) : '';
    const v: unknown = text.startsWith('=') || text === '' ? text : f?.type === 'checkbox' ? text === 'true' : kind === 'currency' && !isNaN(+text) ? this.api.toMinor(+text) : ['number', 'percent'].includes(kind) && !isNaN(+text) ? +text : text;
    this.patch({ values: { ...this.step().values, [name]: v } });
  }
  /** A row given another field, or with none dropped; the others keep their order. */
  protected rename(from: string, to: string) {
    this.patch({ values: Object.fromEntries(this.values().flatMap(([k, v]) => (k !== from ? [[k, v]] : to ? [[to, '']] : []))) });
  }
}

type Open = number | 'when' | 'if' | 'stop' | null;

/**
 * A flow, written as sentences on a rail: When, If, Then. Each sentence opens into its small
 * form. A condition is in the formula language, read as it is typed. Steps move by drag and
 * by the arrow keys; those after an Ask that wait on its answer stand under "If approved" or
 * "If rejected". It is saved as a new version, switched off, and what stops a version
 * running is said before the switch is tried. "Try it on" a record says what each step would
 * do and writes nothing. Beside it are its runs, each a row of dots; a failed one says at
 * which step and why, with the button that goes to fix that step.
 */
@Component({
  selector: 'app-setup-flow',
  imports: [Add, Count, Condition, FlowStep, Glyph, Hold, Info, Late, Lookup, Pop, RouterLink, RunMark, Tile, Words],
  template: `
    <a class="back" routerLink="/setup/flows"><app-i m="back" [s]="14" [b]="true" />Flows</a>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>The flow didn’t load</h2><p>{{ failed() }}</p><div class="state-a"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button><a class="btn quiet" routerLink="/setup/flows">All flows</a></div></div>
    } @else if (!spec()) {
      <div class="fw" role="status" aria-label="Loading"><div><span class="skel" style="width:260px;height:26px;margin-bottom:28px"></span><ol class="fw-rail">@for (r of [0, 1, 2, 3]; track r) {<li class="fw-step"><span class="fw-node"></span><div class="fw-card bone"><span class="skel" style="width:44px"></span><span class="skel" [style.width.%]="30 + r * 9"></span></div></li>}</ol></div></div>
    } @else {
      @let s = spec()!;
      @let f = flow();
      <header class="fw-head">
        <div class="fw-ht" #ht>
          <input class="fw-name" [value]="s.name" placeholder="Name the flow" aria-label="Flow name" [class.invalid]="!!said()['name']" (input)="edit({ name: $any($event.target).value })" />
          <p class="fw-state">
            @if (f) {
              <label class="pp-on" [title]="blocked() && !f.is_active ? blocked() : ''"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="!f.is_active && (!!blocked() || dirty())" aria-label="On" (change)="turn($any($event.target).checked)" /><span>{{ f.is_active ? 'On' : 'Off' }}</span></label>
              @if (f.is_active && f.live_version) {<span class="meta">Version {{ f.live_version }}</span>}
              @if (f.failed_last_day) {<app-late>{{ f.failed_last_day === 1 ? '1 run' : f.failed_last_day + ' runs' }} failed in the last day</app-late>}
              @if (f.waiting_runs) {<span class="meta">{{ f.waiting_runs }} waiting</span>}
              @if (f.last_run_at) {<span class="meta">Last ran {{ since(f.last_run_at) }}</span>}
            } @else {
              <span class="meta">Not saved yet</span>
            }
            @if (said()['name']; as e) {<app-late>{{ e.text }}</app-late>}
          </p>
        </div>
        <span class="grow"></span>
        <div class="fw-acts">
          <a class="fw-pin only-phone" [class.gone]="!headGone()" routerLink="/setup/flows" aria-label="Back to Flows"><app-i m="back" [s]="16" [b]="true" /><b>{{ s.name || 'New flow' }}</b><span class="meta">{{ f ? (f.is_active ? 'On' : 'Off') : 'Not saved yet' }}</span></a>
          @if (s.object) {<button type="button" class="btn" [class.on]="trying()" [attr.aria-pressed]="trying()" (click)="trying.set(!trying()); tried.set(undefined); quiet()">Try it</button>}
          <button type="button" class="btn" [class.primary]="dirty() && !wrong()" [disabled]="!dirty() || busy()" [title]="wrong()" (click)="save()">Save</button>
        </div>
      </header>

      @if (f && waits(); as v) {
        <section class="fw-ver" [class.stop]="!!v.problems?.length || !!unfinished().length" aria-label="The saved version">
          <p><b>Version {{ v.number }}</b> is saved and not running.@if (f.is_active && f.live_version) { Version {{ f.live_version }} still is.}</p>
          @if (v.problems?.length || unfinished().length) {<ul>@for (p of v.problems ?? []; track p) {<li><app-i m="blocks" [s]="16" />{{ p }}</li>}@for (u of unfinished(); track u.at) {<li><app-i m="blocks" [s]="16" /><button type="button" class="fw-fix" (click)="open.set(u.at)">{{ u.text }}</button></li>}</ul>}
          @else {<button type="button" class="btn" [class.primary]="!dirty()" [disabled]="dirty() || busy()" [title]="dirty() ? 'Save first' : ''" (click)="turn(true)">{{ f.is_active ? 'Run version ' + v.number : 'Switch it on' }}</button>}
        </section>
      }
      @if (switchSaid()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ switchSaid() }}</p>}

      @if (f) {
        <nav class="views fw-tabs only-phone" aria-label="Flow"><a [class.on]="tab() === 'steps'" [attr.aria-current]="tab() === 'steps' ? 'page' : null" (click)="tab.set('steps')" tabindex="0" (keydown.enter)="tab.set('steps')">Steps</a><a [class.on]="tab() === 'runs'" [attr.aria-current]="tab() === 'runs' ? 'page' : null" (click)="tab.set('runs')" tabindex="0" (keydown.enter)="tab.set('runs')">Runs@if (runs()?.length; as n) {<app-count [n]="n" />}</a></nav>
      }

      <div class="fw" [class.runs]="tab() === 'runs'">
        <div class="fw-main">
          @if (trying()) {
            <section class="fw-try" aria-label="Try it">
              <label [for]="'fw-try'">Try it on {{ article(object()!.label) }} {{ object()!.label.toLowerCase() }}</label><app-info text="What each step would do to this record as it is now. Nothing is written, sent or asked." />
              <app-lookup for="fw-try" [object]="s.object!" [id]="sample()?.id ?? null" [name]="sample()?.name ?? null" (picked)="tryOn($event)" />
              @if (triedSaid()) {<app-late>{{ triedSaid() }}</app-late>} @else if (tried() && !tried()!.length) {<span class="meta">It has no steps to try.</span>}
            </section>
          }
          <ol class="fw-rail">
            <li class="fw-step" [class.open]="open() === 'when'" [class.bad]="badAt('trigger') || badAt('object')">
              <span class="fw-node dark" [title]="t('flow.node_when', 'When: how the flow starts')" (click)="toggle('when')"><app-i m="when" [s]="18" /></span>
              <div class="fw-card">
                <button type="button" class="fw-line" [attr.aria-expanded]="open() === 'when'" (click)="toggle('when')"><span class="fw-k">When</span>
                  <span class="fw-s">@if (object(); as o) {<span class="fw-o"><app-tile [object]="o.name" size="xs" /><b>{{ article(o.label) === 'an' ? 'An' : 'A' }} {{ o.label.toLowerCase() }}</b></span>}<app-words [words]="whenWords()" /></span>
                  <app-i [m]="open() === 'when' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                @if (open() === 'when') {
                  <div class="fs">
                    <div class="fs-two">
                      <div class="field"><label for="fw-o">About</label><select id="fw-o" [disabled]="!!s.id" [title]="s.id ? 'A flow’s object can’t change: make a new flow' : ''" (change)="edit({ object: $any($event.target).value || undefined, trigger: $any($event.target).value ? (s.trigger === 'time_of_day' ? 'made' : s.trigger) : 'time_of_day', trigger_detail: {}, steps: [] })"><option value="">No record</option>@for (o of objects(); track o.name) {<option [value]="o.name" [selected]="s.object === o.name">{{ o.plural_label }}</option>}</select></div>
                    </div>
                    @if (s.object) {
                      <div class="field"><span class="field-label" id="fw-t">Starts when it</span>
                        <div class="fs-starts" role="radiogroup" aria-labelledby="fw-t" [class.invalid]="badAt('trigger')">
                          @for (t of triggerList(); track t[0]) {@if (t[0] !== 'response_time' || s.object === 'case') {<button type="button" role="radio" class="chip" [class.on]="s.trigger === t[0]" [attr.aria-checked]="s.trigger === t[0]" (click)="s.trigger !== t[0] && edit({ trigger: t[0], trigger_detail: starts(t[0]) })">{{ t[1] }}</button>}}
                        </div>
                      </div>
                    }
                    @switch (s.trigger) {
                      @case ('field_becomes') {
                        <div class="fs-two">
                          <div class="field"><label for="fw-f">Field</label><select id="fw-f" [class.invalid]="badAt('trigger_detail.field')" (change)="detail({ field: $any($event.target).value, value: undefined })"><option value="">Choose</option>@for (x of object()?.fields ?? []; track x.name) {@if (!x.is_read_only || x.type === 'stage') {<option [value]="x.name" [selected]="s.trigger_detail.field === x.name">{{ x.label }}</option>}}</select></div>
                          <div class="field"><label for="fw-v">Becomes</label>
                            @if (becomes(); as c) {<select id="fw-v" [class.invalid]="badAt('trigger_detail.value')" (change)="detail({ value: $any($event.target).value })"><option value="">Choose</option>@for (x of c; track x[0]) {<option [value]="x[0]" [selected]="s.trigger_detail.value + '' === x[0]">{{ x[1] }}</option>}</select>}
                            @else {<input id="fw-v" [value]="s.trigger_detail.value ?? ''" [class.invalid]="badAt('trigger_detail.value')" (input)="detail({ value: $any($event.target).value })" />}
                          </div>
                        </div>
                      }
                      @case ('date_near') {
                        <div class="fs-two">
                          <div class="field"><label for="fw-d">Date</label><select id="fw-d" [class.invalid]="badAt('trigger_detail.field')" (change)="detail({ field: $any($event.target).value })"><option value="">Choose</option>@for (x of dates(); track x.name) {<option [value]="x.name" [selected]="s.trigger_detail.field === x.name">{{ x.label }}</option>}</select></div>
                          <div class="field"><span class="field-label">How far</span><div class="fs-row"><input type="number" min="0" max="365" class="fs-n" aria-label="Days" [value]="abs(s.trigger_detail.days ?? 0)" (input)="detail({ days: +$any($event.target).value * ((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) })" />
                            <div class="seg" role="radiogroup" aria-label="Before or after">@for (b of [[1, 'days before'], [-1, 'days after']]; track b[0]) {<button type="button" role="radio" [attr.aria-checked]="((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) === b[0]" [class.on]="((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) === b[0]" (click)="detail({ days: abs(s.trigger_detail.days ?? 0) * +b[0] || +b[0] })">{{ b[1] }}</button>}</div></div></div>
                        </div>
                        <div class="field"><label for="fw-h">At</label><select id="fw-h" class="fs-h" (change)="detail({ hour: +$any($event.target).value })">@for (h of hours; track h) {<option [value]="h" [selected]="(s.trigger_detail.hour ?? 0) === h">{{ hour(h) }}</option>}</select></div>
                      }
                      @case ('time_of_day') {
                        <div class="field"><label for="fw-h">At</label><input id="fw-h" type="time" class="fs-h" [value]="pad(s.trigger_detail.hour ?? 0) + ':' + pad(s.trigger_detail.minute ?? 0)" (change)="detail({ hour: +$any($event.target).value.slice(0, 2), minute: +$any($event.target).value.slice(3, 5) })" /></div>
                      }
                      @case ('form') {
                        <div class="field"><label for="fw-fm">Form</label><select id="fw-fm" [class.invalid]="badAt('trigger_detail.form')" (change)="detail({ form: +$any($event.target).value })"><option value="0">Choose</option>@for (x of picks().forms; track x.id) {@if (x.object === s.object) {<option [value]="x.id" [selected]="s.trigger_detail.form === x.id">{{ x.name }}</option>}}</select></div>
                      }
                      @case ('activity') {
                        <div class="field"><span class="field-label" id="fw-k">{{ t('flow.kinds_label', 'Of these kinds') }}<app-info [text]="t('flow.kinds_about', 'None chosen is any of them. Mail kept to one person, and mail from a mailbox’s past brought in, starts nothing.')" /></span>
                          <div class="fs-starts" role="group" aria-labelledby="fw-k" [class.invalid]="badAt('trigger_detail.kinds')">@for (k of activities(); track k[0]) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.trigger_detail.kinds?.includes(k[0])" [attr.aria-checked]="!!s.trigger_detail.kinds?.includes(k[0])" (click)="toggleKind(k[0])">{{ k[1] }}</button>}</div></div>
                        <div class="field"><label for="fw-wd">{{ t('flow.says_any', 'Saying any of') }}<app-info [text]="t('flow.says_about', 'Whole words or phrases, in any case, in its subject or its own new words: cancel is not in cancellation. None: whatever it says.')" /></label>
                          <div class="fs-words" [class.invalid]="badAt('trigger_detail.words')">@for (w of s.trigger_detail.words ?? []; track $index) {<span class="chip">{{ w }}<button type="button" class="x" [attr.aria-label]="t('flow.drop_word', 'Drop {word}', { word: w })" (click)="dropWord($index)"><app-i m="close" [s]="12" [b]="true" /></button></span>}
                            <input id="fw-wd" #wd [placeholder]="t('flow.word_eg', 'A word, then Enter')" (keydown.enter)="$event.preventDefault(); addWord(wd)" (keydown.,)="$event.preventDefault(); addWord(wd)" (blur)="addWord(wd)" /></div></div>
                        <div class="field"><span class="field-label" id="fw-al">{{ t('flow.at_least_label', 'How many') }}<app-info [text]="t('flow.at_least_about', 'Counted on the record’s account, or the record itself when it has none. Left empty, one is enough.')" /></span>
                          <div class="fs-row fs-many" role="group" aria-labelledby="fw-al">@for (p of parts('flow.at_least_in', 'At least {n} in {days} days', { n: slot('n'), days: slot('days') }); track $index) {
                            @if (p.slot === 'n') {<input type="number" min="1" max="100" class="fs-n" [attr.aria-label]="t('flow.at_least', 'At least')" [value]="s.trigger_detail.at_least ?? ''" [class.invalid]="badAt('trigger_detail.at_least')" (input)="detail({ at_least: +$any($event.target).value || undefined, days: +$any($event.target).value ? s.trigger_detail.days || 7 : undefined })" />}
                            @else if (p.slot === 'days') {<input type="number" min="1" max="365" class="fs-n" [attr.aria-label]="t('flow.in_days', 'in days')" [disabled]="!s.trigger_detail.at_least" [value]="s.trigger_detail.days ?? ''" (input)="detail({ days: +$any($event.target).value || undefined })" />}
                            @else {<span class="meta">{{ p.text }}</span>}
                          }</div></div>
                      }
                      @case ('response_time') {
                        <div class="fs-two">
                          <div class="field"><label for="fw-m">{{ t('flow.promise', 'Promise') }}</label><select id="fw-m" [class.invalid]="badAt('trigger_detail.metric')" (change)="detail({ metric: $any($event.target).value || undefined })">@for (m of metrics(); track m[0]) {<option [value]="m[0]" [selected]="(s.trigger_detail.metric ?? '') === m[0]">{{ m[1] }}</option>}</select></div>
                          <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.when_promise', 'When')">@for (b of [false, true]; track b) {<button type="button" role="radio" [class.on]="!!s.trigger_detail.warning === b" [attr.aria-checked]="!!s.trigger_detail.warning === b" (click)="detail({ warning: b || undefined })">{{ b ? t('flow.on_warning', 'It warns') : t('flow.on_breach', 'It breaks') }}</button>}</div>
                        </div>
                        <p class="meta fw-else-how">{{ t('flow.promise_once', 'Once for each case and promise, when the bell tells its owner.') }}</p>
                      }
                      @case ('by_hand') {
                        <p class="meta fw-else-how">{{ t('flow.hand_how', 'Only when someone runs it: Run a flow, in a record’s menu or on a list’s selection.') }}</p>
                      }
                    }
                    @if (s.object) {
                      <div class="field"><span class="field-label" id="fw-r">{{ t('flow.runs_label', 'Runs for a record') }}<app-info [text]="t('flow.runs_about', 'Each time its start is met; once ever; or at most once a calendar day or week. Run by hand, it keeps to this too.')" /></span>
                        <div class="fs-starts" role="radiogroup" aria-labelledby="fw-r" [class.invalid]="badAt('runs')">@for (r of runsFor(); track r[0]) {<button type="button" role="radio" class="chip" [class.on]="(s.runs ?? 'each') === r[0]" [attr.aria-checked]="(s.runs ?? 'each') === r[0]" (click)="edit({ runs: r[0] === 'each' ? undefined : $any(r[0]) })">{{ r[1] }}</button>}</div></div>
                      <div class="field"><span class="field-label" id="fw-rb">{{ t('flow.run_by_label', 'Run by hand by') }}<app-info [text]="t('flow.run_by_about', 'Admins always may. Whoever else holds a role ticked here may run it on records they may change.')" /></span>
                        <div class="fs-starts" role="group" aria-labelledby="fw-rb" [class.invalid]="badAt('run_by')"><span class="chip on" aria-disabled="true">{{ t('flow.admins', 'Admins') }}</span>@for (r of runRoles(); track r.name) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.run_by?.includes(r.name)" [attr.aria-checked]="!!s.run_by?.includes(r.name)" (click)="toggleRole(r.name)">{{ r.title }}</button>}</div></div>
                    }
                    @for (e of saidUnder(['object', 'trigger', 'trigger_detail', 'runs', 'run_by']); track e) {<app-late>{{ e }}</app-late>}
                  </div>
                }
              </div>
            </li>

            @if (s.object && (s.criteria || open() === 'if')) {
              <li class="fw-step" [class.open]="open() === 'if'" [class.bad]="!!said()['criteria']">
                <span class="fw-node" [title]="t('flow.node_if', 'If: only when its condition holds')" (click)="toggle('if')"><app-i m="if" [s]="18" /></span>
                <div class="fw-card">
                  <button type="button" class="fw-line" [attr.aria-expanded]="open() === 'if'" (click)="toggle('if')"><span class="fw-k">If</span><span class="fw-s"><app-words [words]="ifWords()" /></span><span class="fw-else">else stop</span><app-i [m]="open() === 'if' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                  @if (tried()?.[0]?.step === -1) {<p class="fw-would stop"><app-i m="blocks" [s]="14" />{{ tried()![0].did }}</p>}
                  @if (open() === 'if') {
                    <div class="fs" appHold>
                      @if (becomesHint(); as h) {
                        <p class="fw-hint" role="status"><app-i m="when" [s]="14" /><span>{{ ifWord(h) }}</span><button type="button" class="btn sm" (click)="toBecomes(h)">{{ onlyWord(h) }}</button></p>
                      }
                      <app-condition inputId="fw-if" [rows]="2" label="If" [formula]="true" [object]="object()!" [changes]="!['date_near', 'form', 'time_of_day'].includes(s.trigger)" [value]="s.criteria" (valueChange)="edit({ criteria: $event }); check('criteria', $event, true)" [fields]="fields()" [error]="said()['criteria']?.text" [pos]="said()['criteria']?.pos" [ok]="read()['criteria'] === s.criteria ? 'Reads well' : ''" />
                      <p class="meta fw-else-how">{{ t('flow.else_how', 'Otherwise the flow stops here. For steps that run in one case and not another, give each step its own Only if.') }}</p>
                      <div class="fs-f"><span class="grow"></span><app-info text="ISCHANGED(field), PRIORVALUE(field) and ISNEW() ask what the save changed." /><button type="button" class="btn quiet sm" (click)="edit({ criteria: '' }); open.set(null)"><app-i m="delete" [s]="16" />Remove</button></div>
                    </div>
                  }
                </div>
              </li>
            } @else if (s.object) {
              <li class="fw-gap"><button type="button" (click)="open.set('if')"><app-add>Only if</app-add></button>@if (s.stop_when === undefined) {<button type="button" (click)="edit({ stop_when: '' }); open.set('stop')"><app-add>{{ t('flow.stop_when', 'Stop when') }}</app-add></button>}</li>
            }
            @if (s.object && s.stop_when !== undefined) {
              <li class="fw-step" [class.open]="open() === 'stop'" [class.bad]="!!said()['stop_when']">
                <span class="fw-node" [title]="t('flow.node_stop', 'Stop when: a run under way ends once its record meets this')" (click)="toggle('stop')"><app-i m="blocks" [s]="18" /></span>
                <div class="fw-card">
                  <button type="button" class="fw-line" [attr.aria-expanded]="open() === 'stop'" (click)="toggle('stop')"><span class="fw-k">{{ t('flow.stop_when', 'Stop when') }}</span><span class="fw-s"><app-words [words]="stopWords()" /></span><app-i [m]="open() === 'stop' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                  @if (open() === 'stop') {
                    <div class="fs" appHold>
                      <app-condition inputId="fw-stop" [rows]="2" [label]="t('flow.stop_when', 'Stop when')" [formula]="true" [object]="object()!" [changes]="false" [value]="s.stop_when" (valueChange)="edit({ stop_when: $event }); check('stop_when', $event, false)" [fields]="fields()" [error]="said()['stop_when']?.text" [pos]="said()['stop_when']?.pos" [ok]="read()['stop_when'] === s.stop_when ? 'Reads well' : ''" />
                      <p class="meta fw-else-how">{{ t('flow.stop_how', 'A run under way ends once its record meets this: as the record is saved, as an activity is logged on it, and before each step. What it did stays done.') }}</p>
                      <div class="fs-f"><span class="grow"></span><button type="button" class="btn quiet sm" (click)="edit({ stop_when: undefined }); open.set(null)"><app-i m="delete" [s]="16" />Remove</button></div>
                    </div>
                  }
                </div>
              </li>
            } @else if (s.object && (s.criteria || open() === 'if')) {
              <li class="fw-gap"><button type="button" (click)="edit({ stop_when: '' }); open.set('stop')"><app-add>{{ t('flow.stop_when', 'Stop when') }}</app-add></button></li>
            }

            @for (st of s.steps; track $index; let i = $index) {
              @if (st.on && s.steps[i - 1]?.on !== st.on) {<li class="fw-fork"><span class="fw-node sm"><app-i m="if" [s]="14" /></span><span>{{ forkWord(st.on) }}</span></li>}
              <li class="fw-step" [class.sub]="!!st.on" [class.open]="open() === i" [class.bad]="stepBad(i)" [class.todo]="!stepBad(i) && needs(i)" [class.over]="over() === i" draggable="true" (dragstart)="dragged = i" (dragend)="dragged = -1; over.set(-1)" (dragover)="overStep($event, i)" (drop)="drop(i)">
                <span class="fw-node" [title]="needOf(i) || t('flow.node_step', 'Step {n}: {kind}', { n: i + 1, kind: kind(st.do).verb })" (click)="toggle(i)"><app-i [m]="kind(st.do).glyph" [s]="18" /><span class="fw-num" aria-hidden="true">{{ i + 1 }}</span></span>
                <div class="fw-card">
                  <div class="fw-line">
                    <button type="button" class="vgrip" [attr.aria-label]="'Move step ' + (i + 1) + ' with the arrow keys'" (keydown)="moveKey($event, i)"><app-i m="drag" [s]="14" /></button>
                    <button type="button" class="fw-open" [attr.aria-expanded]="open() === i" [attr.aria-label]="'Step ' + (i + 1) + ': ' + kind(st.do).verb" (click)="toggle(i)"><span class="fw-k">Then<small class="fw-kn">@for (p of parts('flow.step_n', 'Step {n}', { n: slot('n') }); track $index) {@if (p.slot) {<span class="fw-numk">{{ i + 1 }}</span>} @else {{{ p.text }}}}</small></span>
                      <span class="fw-s"><b>{{ kind(st.do).verb }}</b><app-words [words]="stepWords()[i]" />@if (st.if && st.do !== 'branch') {<span class="fw-if"><span>if</span><app-words [words]="ifOf(st.if)" /></span>}</span>
                      <app-i [m]="open() === i ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                  </div>
                  @if (st.do === 'ask' && i === 0 && ['changed', 'made_or_changed', 'field_becomes'].includes(s.trigger)) {<p class="meta fw-holds"><app-i m="blocks" [s]="14" />Holds the change until answered</p>}
                  @if (!stepBad(i) && stepNeed(i); as n) {<p class="fw-would todo"><app-i m="warns" [s]="14" />{{ n }}</p>}
                  @if (failedHere() === i && lastFailed(); as r) {<p class="fw-would bad"><app-late>{{ r.fix || r.error }}</app-late></p>}
                  @if (triedAt(i); as d) {<p class="fw-would" [class.bad]="!!d.error" [class.skip]="!!d.did?.startsWith('Skipped')">@if (d.error) {<app-late>{{ d.error }}</app-late>} @else {<app-i [m]="d.did?.startsWith('Skipped') ? 'more' : 'then'" [s]="14" [b]="true" />{{ d.did }}}</p>}
                  @if (open() === i) {<app-flow-step appHold [step]="st" [spec]="s" [picks]="picks()" [said]="saidOf(i)" [read]="read()['steps.' + i + '.if'] ?? ''" [after]="afterOf(i)" (stepChange)="setStep(i, $event)" (removed)="removeStep(i)" (typed)="check('steps.' + i + '.if', $event, false)" />}
                </div>
              </li>
            }
            <li class="fw-addrow">
              <button type="button" class="fw-add" #ab aria-haspopup="menu" (click)="adder.toggle(ab)"><span class="fw-node dash"><app-i m="add" [s]="18" /></span>Add a step</button>
              @if (said()['steps']; as e) {<app-late>{{ e.text }}</app-late>}
            </li>
          </ol>
          <app-pop #adder role="menu" [label]="'Add a step'">
            @for (k of kinds(); track k.do) {@if ((s.object || ['wait', 'call', 'tell', 'create'].includes(k.do)) && (k.do !== 'skills' || s.object === 'case') && (k.do !== 'enrol' || s.object === 'lead' || s.object === 'contact')) {<button type="button" role="menuitem" (click)="addStep(k.do)"><app-i [m]="k.glyph" [s]="18" />{{ k.add }}</button>}}
          </app-pop>
        </div>

        @if (f) {
          <aside class="card fw-runs" aria-label="Runs">
            <div class="card-h hide-phone"><h2>Runs</h2>@if (runs()?.length) {<span class="n">{{ runs()!.length === 20 ? 'The last 20' : runs()!.length }}</span>}</div>
            @if (key().length) {<p class="rn-key" [attr.aria-label]="t('flow.key', 'What a run’s dots say')">@for (k of key(); track k[0]) {<span><app-run [dots]="[k[0]]" />{{ k[1] }}</span>}</p>}
            @if (runsFailed()) {
              <div class="state small" role="alert"><p>{{ runsFailed() }}</p><button type="button" class="btn sm" (click)="loadRuns()"><app-i m="refresh" [s]="16" />Try again</button></div>
            } @else if (!runs()) {
              <ul class="rn" role="status" aria-label="Loading">@for (r of [0, 1, 2]; track r) {<li class="rn-bone"><span class="skel" style="width:96px"></span><span class="grow"></span><span class="skel" style="width:70px"></span></li>}</ul>
            } @else if (!runs()!.length) {
              <div class="state small"><app-run [dots]="noDots" label="No runs yet" /><p>{{ f.is_active ? 'It hasn’t run yet.' : t('flow.no_runs', 'No runs yet.') }}</p></div>
            } @else {
              <ul class="rn">
                @for (r of runs(); track r.id) {
                  <li [class.failed]="r.state === 'failed'">
                    <button type="button" class="rn-h" [attr.aria-expanded]="seen() === r.id" (click)="seen.set(seen() === r.id ? 0 : r.id)">
                      <span class="rn-t"><b>{{ r.name || (r.record_id ? 'A record you may not see' : 'No record') }}</b><span class="meta">{{ when(r.started_at) }}</span></span>
                      <app-run [dots]="runDots(r)" [label]="r.state" />
                      <span class="rn-e">
                        @switch (r.state) {
                          @case ('done') {<span class="meta">Done</span>}
                          @case ('failed') {<app-late>Failed</app-late>}
                          @case ('stopped') {<span class="meta">{{ t('flow.stopped', 'Stopped') }}</span>}
                          @case ('waiting') {<span class="rn-w"><app-i [m]="r.wake_at ? 'wait' : 'ask'" [s]="14" />{{ r.wake_at ? left(r.wake_at) : 'An answer' }}</span>}
                          @default {<span class="meta">Running</span>}
                        }
                      </span>
                    </button>
                    @if (r.state === 'failed') {
                      <div class="rn-fail">
                        @if (r.fix) {
                          <p><b>{{ r.fix }}</b><br /><span class="meta">The save was refused: “{{ r.error }}”</span></p>
                        } @else {
                          <p><b>Step {{ r.next_step + 1 }}</b>@if (s.steps[r.next_step] && r.version === latest()?.number) { · {{ kind(s.steps[r.next_step].do).verb }}}<br />{{ r.error }}</p>
                        }
                        <div class="rn-a">
                          @if (r.fix || !r.can_retry) {
                            <button type="button" class="btn sm" [class.primary]="act() === 'fix' && r === lastFailed()" (click)="fix(r)">Fix step {{ r.next_step + 1 }}</button>
                            <button type="button" class="btn sm" [disabled]="!r.can_retry" [title]="r.retry_blocked ?? ''" (click)="retry(r)">Try again</button>
                          } @else {
                            @if (r.record_id && r.object) {<a class="btn sm" [class.primary]="act() === 'fix' && r === lastFailed()" [routerLink]="['/o', r.object, r.record_id]">Open the {{ api.object(r.object)?.label?.toLowerCase() }}</a>}
                            <button type="button" class="btn sm" [class.primary]="act() === 'fix' && r === lastFailed() && !(r.record_id && r.object)" (click)="retry(r)">Try again</button>
                          }
                        </div>
                        @if (!r.can_retry && r.retry_blocked) {<p class="meta">{{ r.retry_blocked }}</p>}
                      </div>
                    } @else if (r.state === 'waiting' && seen() !== r.id) {
                      <p class="rn-wait meta">{{ waitsFor(r) }}</p>
                    }
                    @if (seen() === r.id) {
                      <p class="rn-why"><app-i m="when" [s]="14" /><span>{{ startedWhy(r) }}</span></p>
                      <ol class="rn-steps">
                        @for (line of trace(r); track $index; let i = $index) {
                          <li [class.bad]="line.bad" [class.skip]="line.skip"><span class="rn-n">{{ i + 1 }}</span><span class="rn-d">@for (d of line.done; track $index) {@if (d.error) {<app-late>{{ d.fix || d.error }}</app-late>} @else {<span>{{ did(d) }}</span>}
                            @if (d.record_id && d.object && d.name) {<a class="rchip" [routerLink]="['/o', d.object, d.record_id]"><app-tile [object]="d.object" size="xs" /><span>{{ d.name }}</span></a>}
                            @if (d.sent; as c) {<a [class]="'rn-sent ' + c.state" routerLink="/setup/api" [queryParams]="{ hook: hookOf(r, d) }"><app-i [m]="c.state === 'sent' ? 'done' : c.state === 'failed' ? 'late' : c.state === 'held' ? 'held' : 'wait'" [s]="14" [b]="true" />{{ sentNow(c) }}</a>}} @empty {<span class="meta">Not reached</span>}</span></li>
                        }
                      </ol>
                      @if (r.state === 'stopped' && r.steps.at(-1)?.held; as held) {
                        <p class="rn-why"><app-i m="blocks" [s]="14" /><span>@for (p of parts('flow.why_stopped', 'Stopped: its record met {condition}', { condition: slot('condition') }); track $index) {@if (p.slot) {<app-words [words]="ifOf(held)" />} @else {{{ p.text }}}}</span></p>
                      } @else if (r.state === 'done') {
                        <p class="rn-why"><app-i m="done" [s]="14" /><span>{{ t('flow.why_done', 'It ran to its last step.') }}</span></p>
                      }
                      @if (r.record_id && r.object && r.name || r.version !== latest()?.number) {<p class="rn-foot meta">@if (r.version !== latest()?.number) {<span>Ran version {{ r.version }}</span>}<span class="grow"></span>@if (r.record_id && r.object && r.name) {<a [routerLink]="['/o', r.object, r.record_id]">Open the {{ api.object(r.object)?.label?.toLowerCase() }}</a>}</p>}
                    }
                  </li>
                }
              </ul>
            }
          </aside>
        }
      </div>
    }
  `,
})
export class SetupFlow {
  readonly id = input('');
  readonly tabName = input('', { alias: 'tab' });
  readonly step = input('');

  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly mail = inject(MailApi);
  private readonly desk = inject(Support);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly kinds = kinds;
  protected readonly activities = activities;
  protected readonly metrics = metrics;
  protected readonly runsFor = runsFor;
  protected readonly kind = kind;
  protected readonly article = article;
  protected readonly hour = hour;
  protected readonly when = when;
  protected readonly since = since;
  protected readonly runDots = runDots;
  protected readonly abs = Math.abs;
  protected readonly hours = Array.from({ length: 24 }, (_, i) => i);
  protected readonly noDots: RunDot[] = ['', '', '', ''];
  protected pad(n: number) { return String(n).padStart(2, '0'); }

  protected readonly flow = signal<Flow | undefined>(undefined);
  protected readonly spec = signal<FlowSpec | undefined>(undefined);
  protected readonly picks = signal<Picks>({ templates: [], webhooks: [], forms: [] });
  protected readonly failed = signal('');
  protected readonly said = signal<Said>({});
  /** Each condition as the server last read it without complaint: only that is said to read well. */
  protected readonly read = signal<Record<string, string>>({});
  protected readonly switchSaid = signal('');
  protected readonly busy = signal(false);
  protected readonly open = signal<Open>(null);
  protected readonly tab = signal<'steps' | 'runs'>('steps');
  protected readonly runs = signal<Run[] | undefined>(undefined);
  protected readonly runsFailed = signal('');
  protected readonly seen = signal(0);
  protected readonly trying = signal(false);
  protected readonly sample = signal<Hit | undefined>(undefined);
  protected readonly tried = signal<Done[] | undefined>(undefined);
  protected readonly triedSaid = signal('');
  protected readonly over = signal(-1);
  protected dragged = -1;
  private checking = 0;

  protected readonly latest = computed<FlowVersion | undefined>(() => this.flow()?.versions?.[0]);
  private readonly savedSpec = computed(() => (this.latest() ? canon(clean(this.latest()!)) : ''));
  protected readonly dirty = computed(() => !!this.spec() && canon(clean(this.spec()!)) !== this.savedSpec());
  /** The newest version, while it is not the one that runs. */
  protected readonly waits = computed(() => {
    const f = this.flow(), v = this.latest();
    return f && v && (!f.is_active || f.live_version !== v.number) ? v : undefined;
  });
  /** What stops the newest version running, to say before the switch is tried. */
  protected readonly blocked = computed(() => this.latest()?.problems?.[0] ?? '');
  protected readonly object = computed(() => this.api.object(this.spec()?.object ?? ''));
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record'));
  protected readonly fields = computed(() => (this.object() ? insertable(this.object()!) : []));
  protected readonly example = computed(() => exampleOf(this.fields(), f => this.api.kind(f)));
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly slot = slot;
  protected readonly dates = computed(() => (this.object()?.fields ?? []).filter(f => ['date', 'datetime'].includes(this.api.kind(f))));
  protected readonly triggerList = computed(() => triggers().filter(t => (t[0] === 'time_of_day') === !this.spec()?.object));
  private readonly names = computed<Names>(() => {
    const p = this.picks(), a = p.access;
    return {
      user: id => a?.people.find(x => x.id === id)?.name ?? this.api.people().get(id) ?? 'Someone gone',
      team: id => a?.teams.find(x => x.id === id)?.name ?? 'A team that is gone',
      role: name => a?.roles.find(x => x.name === name)?.title ?? name,
      template: id => p.templates.find(x => x.id === id)?.name ?? 'an email',
      webhook: id => p.webhooks.find(x => x.id === id)?.name ?? 'an address',
      form: id => p.forms.find(x => x.id === id)?.name ?? 'a form',
      skill: id => p.skills?.flatMap(k => k.skills).find(x => x.id === id)?.name ?? t('flow.a_skill', 'a skill'),
      sequence: id => p.sequences?.find(x => x.id === id)?.name ?? t('flow.a_sequence', 'a sequence'),
      teams: id => p.teamsChannels?.find(x => x.id === id)?.name ?? t('flow.a_teams_channel', 'a Teams channel'),
      slack: (id, named) => slackName(p.slackChannels, id, named),
    };
  });
  protected readonly stopWords = computed(() => (this.spec()!.stop_when?.trim() ? condition(this.api, this.spec()!.object, this.spec()!.stop_when!) : [{ k: 'need', v: 'Write the condition' } as Word]));
  /** The roles a flow may let run it by hand: every one but Admin, who always may. */
  protected readonly runRoles = computed(() => (this.picks().access?.roles ?? []).filter(r => r.name !== 'admin'));
  protected readonly whenWords = computed(() => whenWords(this.api, this.spec()!, this.names()));
  protected readonly ifWords = computed(() => (this.spec()!.criteria.trim() ? condition(this.api, this.spec()!.object, this.spec()!.criteria) : [{ k: 'need', v: 'Write the condition' } as Word]));
  protected readonly stepWords = computed(() => this.spec()!.steps.map(s => does(this.api, this.spec()!, s, this.names())));
  /** The step a field of what is being set becomes a picklist of, in the When form. */
  protected readonly becomes = computed<[string, string][] | undefined>(() => {
    const f = this.object()?.fields.find(x => x.name === this.spec()!.trigger_detail.field);
    if (f?.type === 'stage') return (this.api.cat()?.pipelines ?? []).filter(p => p.object === this.object()!.name).flatMap(p => p.stages.map(st => [String(st.id), st.name] as [string, string]));
    if (f?.type === 'checkbox') return [['true', 'Yes'], ['false', 'No']];
    return f?.values?.length ? f.values.filter(v => v.is_active).map(v => [v.value, v.label]) : undefined;
  });
  /**
   * A condition that only asks whether a picklist or a stage holds a value, on a flow that starts
   * at every change: it runs at every save while the value holds. The flow that starts when the
   * field changes to the value is one press away.
   */
  protected readonly becomesHint = computed(() => {
    const s = this.spec(), o = this.object();
    if (!s || !o || !['changed', 'made_or_changed'].includes(s.trigger)) return undefined;
    const m = /^\s*ISPICKVAL\s*\(\s*([\w.]+)\s*,\s*"([^"]*)"\s*\)\s*$/i.exec(s.criteria) ?? /^\s*([\w.]+)\s*==?\s*"([^"]*)"\s*$/.exec(s.criteria);
    const f = m && o.fields.find(x => ['stage', 'picklist'].includes(x.type) && [x.name.toLowerCase(), token(x).toLowerCase(), ((x as { alias?: string }).alias ?? '').toLowerCase()].includes(m[1].toLowerCase()));
    if (!f) return undefined;
    const stage = f.type === 'stage' ? (this.api.cat()?.pipelines ?? []).filter(p => p.object === o.name).flatMap(p => p.stages).find(st => st.name === m![2]) : undefined;
    const value = f.type === 'stage' ? (stage ? String(stage.id) : undefined) : f.values?.find(v => v.value === m![2] || v.label === m![2])?.value;
    return value === undefined ? undefined : { field: f.name, label: f.label, value, said: m![2] };
  });
  protected ifWord(h: { label: string; said: string }) { return t('flow.runs_while', 'It runs at every save while {field} is {value}.', { field: h.label, value: h.said }); }
  protected onlyWord(h: { label: string; said: string }) { return t('flow.only_when_moves', 'Only when it changes to {value}', { value: h.said }); }
  protected toBecomes(h: { field: string; value: string }) {
    this.edit({ trigger: 'field_becomes', trigger_detail: { field: h.field, value: h.value }, criteria: '' });
    this.check('criteria', '', true);
    this.open.set('when');
  }
  /** The newest failed run, and the step it failed at, while the flow is still the version it ran. */
  protected readonly lastFailed = computed(() => this.runs()?.find(r => r.state === 'failed'));
  protected readonly failedHere = computed(() => (this.lastFailed() && this.runs()![0] === this.lastFailed() && this.lastFailed()!.version === this.latest()?.number && !this.dirty() ? this.lastFailed()!.next_step : -1));
  /** What a step still waits to be told, as the band says it: "Step 4 still needs a value". */
  protected readonly unfinished = computed(() => this.stepWords().flatMap((w, i) => w.filter(x => x.k === 'need').slice(0, 1).map(x => ({ at: i, text: /^(a|an) /.test(x.v) ? `Step ${i + 1} still needs ${x.v}` : `Step ${i + 1}: ${x.v.charAt(0).toLowerCase() + x.v.slice(1)}` }))));
  protected needs(i: number) { return this.unfinished().some(u => u.at === i); }
  /** What a step ringed amber still needs, said on the step itself, whose number is beside it already. */
  protected stepNeed(i: number) {
    const v = this.stepWords()[i]?.find(x => x.k === 'need')?.v;
    return !v ? '' : /^(a|an) /.test(v) ? t('flow.step_still_needs', 'Still needs {what}', { what: v }) : v;
  }
  /** The dots the runs shown use, each with its word: the key read once. */
  protected readonly key = computed(() => {
    const words: [RunDot, string][] = [['ok', t('flow.dot_done', 'done')], ['now', t('flow.dot_now', 'here now')], ['bad', t('flow.dot_failed', 'failed here')],
      ['skip', t('flow.dot_skipped', 'passed over')], ['', t('flow.dot_not_reached', 'not reached')]];
    const used = new Set((this.runs() ?? []).flatMap(r => runDots(r)));
    return words.filter(([d]) => used.has(d));
  });
  /** The page's head, while it is in view; once it scrolls away, the strip pinned under the bar names the flow instead. */
  private readonly head = viewChild<ElementRef<HTMLElement>>('ht');
  protected readonly headGone = signal(false);
  /** What a toast said is old news once something else is asked: it never stands over the answer. One that can still undo stays. */
  protected quiet() { for (const x of this.toasts.shown()) if (!x.undo) this.toasts.end(x, false); }
  /** What a step ringed amber still needs, said beside it. */
  protected needOf(i: number) { return this.unfinished().find(u => u.at === i)?.text ?? ''; }
  /** Why the flow can't work as it stands: what the server marked, or a step not finished. Save stands back while it is so. */
  protected readonly wrong = computed(() => Object.values(this.said())[0]?.text ?? this.unfinished()[0]?.text ?? '');
  /** The view's one filled button: Save while something changed; then the switch for a version that can run; then what fixes the last run, if it failed. */
  protected readonly act = computed(() => (this.dirty() ? 'save' : this.waits() && !this.waits()!.problems?.length ? 'switch' : this.lastFailed() && this.runs()![0] === this.lastFailed() ? 'fix' : ''));

  constructor() {
    // The catalog is read again whenever anything in it changes: only another flow, or the catalog's first arrival, loads the flow again, so what is being written is kept.
    const ready = computed(() => !!this.api.cat());
    effect(() => {
      this.id();
      if (this.api.browser && ready()) untracked(() => this.load());
    });
    effect(() => {
      if (this.tabName() === 'runs') this.tab.set('runs');
    });
    effect(onCleanup => {
      const el = this.head()?.nativeElement;
      if (!el) return;
      // Gone once it is under the bar and the strip pinned beneath it.
      const seen = new IntersectionObserver(([e]) => this.headGone.set(!e.isIntersecting), { rootMargin: '-120px 0px 0px 0px' });
      seen.observe(el);
      onCleanup(() => seen.disconnect());
    });
    if (this.api.browser) {
      // A flow's runs follow what it does to records: read again a moment after anything changes.
      let soon: ReturnType<typeof setTimeout> | undefined;
      const stop = this.api.onChange(() => {
        clearTimeout(soon);
        soon = setTimeout(() => this.flow() && this.refresh(), 600);
      });
      effect(onCleanup => onCleanup(() => { stop(); clearTimeout(soon); }));
    }
  }

  protected async load() {
    this.failed.set('');
    this.said.set({});
    const s = this.setup;
    Promise.all([s.access(), s.templates(), s.webhooks(), s.forms(), this.desk.skills(true)]).then(([access, templates, webhooks, forms, skills]) => this.picks.update(p => ({ ...p, access, templates, webhooks, forms, skills })), () => {});
    // What a Tell may post to and an Enrol enrols in: each only adds choices, so one that fails to load takes none away.
    this.mail.sequences().then(sequences => this.picks.update(p => ({ ...p, sequences })), () => {});
    this.mail.connections().then(c => {
      const slack = !!c.apps?.some(a => a.kind === 'slack' && a.has_secret);
      this.picks.update(p => ({ ...p, slack, teamsChannels: c.teams?.channels }));
      if (slack) s.slackChannels().then(slackChannels => this.picks.update(p => ({ ...p, slackChannels })), () => {});
    }, () => {});
    if (this.id() === 'new' || !this.id()) {
      this.flow.set(undefined);
      this.spec.set({ name: '', object: 'lead', trigger: 'made', trigger_detail: {}, criteria: '', steps: [] });
      this.open.set(null);
      return;
    }
    try {
      this.took(await s.flow(+this.id()));
      if (this.step()) this.open.set(+this.step());
      this.loadRuns();
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  private took(f: Flow) {
    this.flow.set(f);
    this.spec.set(structuredClone(clean(f.versions![0])));
  }
  protected async loadRuns() {
    this.runsFailed.set('');
    try {
      this.runs.set(await this.setup.runs(+this.id()));
    } catch (e) {
      this.runsFailed.set(refusal(e).lines[0].text);
    }
  }
  /** The flow's state and runs, read again; what is being edited stays as it is. */
  private async refresh() {
    const f = await this.setup.flow(this.flow()!.id).catch(() => undefined);
    if (f) this.flow.set(f);
    this.loadRuns();
  }

  // ---- Editing.
  protected edit(patch: Partial<FlowSpec>) {
    this.spec.update(s => ({ ...s!, ...patch }));
    this.tried.set(undefined);
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !Object.keys(patch).some(p => k === p || k.startsWith(p + '.')))));
  }
  protected detail(patch: Partial<FlowSpec['trigger_detail']>) { this.edit({ trigger_detail: { ...this.spec()!.trigger_detail, ...patch } }); }
  /** What a trigger starts with. */
  protected starts(trigger: string): FlowSpec['trigger_detail'] { return trigger === 'date_near' ? { days: 1, hour: 9 } : trigger === 'time_of_day' ? { hour: 9, minute: 0 } : {}; }
  protected toggleKind(k: string) {
    const now = this.spec()!.trigger_detail.kinds ?? [];
    this.detail({ kinds: now.includes(k) ? now.filter(x => x !== k) : [...now, k] });
  }
  /** A word or phrase typed for an activity to say: kept once, as typed. */
  protected addWord(input: HTMLInputElement) {
    const w = input.value.trim(), now = this.spec()!.trigger_detail.words ?? [];
    input.value = '';
    if (w && !now.some(x => x.toLowerCase() === w.toLowerCase())) this.detail({ words: [...now, w] });
  }
  protected dropWord(i: number) { this.detail({ words: (this.spec()!.trigger_detail.words ?? []).filter((_, j) => j !== i) }); }
  protected toggleRole(role: string) {
    const now = this.spec()!.run_by ?? [];
    this.edit({ run_by: now.includes(role) ? now.filter(x => x !== role) : [...now, role] });
  }
  protected toggle(what: Open) { this.open.set(this.open() === what ? null : what); }
  protected setStep(i: number, st: Step) {
    this.spec.update(s => ({ ...s!, steps: s!.steps.map((x, j) => (j === i ? st : x)) }));
    this.tried.set(undefined);
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith(`steps.${i}`) || k === `steps.${i}.if`)));
  }
  protected addStep(kind: string) {
    const after = this.spec()!.steps.at(-1)?.on;
    const last = this.spec()!.steps.at(-1), on = last?.do === 'branch' ? 'yes' : kind === 'branch' && (after === 'yes' || after === 'no') ? undefined : after;
    this.spec.update(s => ({ ...s!, steps: [...s!.steps, { do: kind, ...(kind === 'wait' ? { days: 1 } : kind === 'task' ? { owner: true } : kind === 'branch' ? { if: '' } : {}), ...(on ? { on } : {}) }] }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => k !== 'steps')));
    this.open.set(this.spec()!.steps.length - 1);
  }
  protected removeStep(i: number) {
    this.spec.update(s => ({ ...s!, steps: s!.steps.filter((_, j) => j !== i) }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith('steps.'))));
    this.open.set(null);
  }
  /** What comes before a step that it may run on one way of: an Ask, an If with its Otherwise. */
  protected afterOf(i: number) {
    const before = this.spec()!.steps.slice(0, i);
    return { ask: before.some(s => s.do === 'ask'), branch: before.some(s => s.do === 'branch') };
  }
  protected forkWord(on: string) { return { approved: 'If approved', rejected: 'If rejected', yes: t('flow.if_yes', 'If it holds'), no: t('flow.if_no', 'Otherwise') }[on] ?? on; }
  protected overStep(e: Event, i: number) {
    if (this.dragged < 0) return;
    e.preventDefault();
    this.over.set(i);
  }
  protected drop(to: number) {
    const from = this.dragged;
    this.dragged = -1;
    this.over.set(-1);
    if (from < 0 || from === to) return;
    const steps = [...this.spec()!.steps];
    steps.splice(to, 0, steps.splice(from, 1)[0]);
    this.spec.update(s => ({ ...s!, steps }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith('steps.'))));
    this.open.set(null);
    this.tried.set(undefined);
  }
  protected moveKey(e: KeyboardEvent, i: number) {
    const to = e.key === 'ArrowUp' ? i - 1 : e.key === 'ArrowDown' ? i + 1 : -1;
    if (to < 0 || to >= this.spec()!.steps.length) return;
    e.preventDefault();
    this.dragged = i;
    this.drop(to);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.fw-rail .fw-line .vgrip')[to]?.focus());
  }

  // ---- What the server said, by where it is: "steps.2.if:14" is step 3's Only if, its 14th character.
  protected badAt(place: string) { return !!this.said()[place]; }
  protected stepBad(i: number) { return this.failedHere() === i || Object.keys(this.said()).some(k => k === `steps.${i}` || k.startsWith(`steps.${i}.`)) || !!this.triedAt(i)?.error; }
  protected saidOf(i: number): Said {
    const at = `steps.${i}`;
    return Object.fromEntries(Object.entries(this.said()).filter(([k]) => k === at || k.startsWith(at + '.')).map(([k, v]) => [k.slice(at.length + 1), v]));
  }
  protected saidUnder(places: string[]) { return Object.entries(this.said()).filter(([k]) => places.some(p => k === p || k.startsWith(p + '.'))).map(([, v]) => v.text); }
  protected ifOf(text: string) { return condition(this.api, this.spec()!.object, text); }
  private refused(e: unknown) {
    const out: Said = {};
    for (const l of refusal(e).lines) {
      const [, place, pos] = /^(.*?)(?::(\d+))?$/.exec(l.field)!;
      out[place] ??= { text: l.text, pos: pos ? +pos : undefined };
    }
    this.said.set(out);
    const first = Object.keys(out)[0] ?? '', step = /^steps\.(\d+)/.exec(first);
    const when = first.startsWith('trigger') || ['object', 'runs', 'run_by'].includes(first);
    this.open.set(step ? +step[1] : first === 'criteria' ? 'if' : first === 'stop_when' ? 'stop' : when ? 'when' : this.open());
    if (!first || (!step && !when && !['criteria', 'stop_when', 'name', 'steps'].includes(first))) this.switchSaid.set(refusal(e).lines.map(l => l.text).join(' '));
    this.tab.set('steps');
  }
  /** A condition, read by the server as it is typed: its sentence goes where a save's would. */
  protected check(place: string, text: string, rule: boolean) {
    const n = ++this.checking;
    setTimeout(async () => {
      if (n !== this.checking) return;
      const c: Checked = text.trim() ? await this.setup.check(this.spec()!.object!, text, 'checkbox', rule && !['date_near', 'form', 'activity', 'response_time', 'by_hand'].includes(this.spec()!.trigger)).catch(e => ({ error: refusal(e).lines[0].text })) : {};
      if (n !== this.checking) return;
      this.said.update(all => ({ ...Object.fromEntries(Object.entries(all).filter(([k]) => k !== place)), ...(c.error ? { [place]: { text: c.error, pos: c.pos } } : {}) }));
      this.read.update(all => ({ ...all, [place]: c.error ? '' : text }));
    }, 250);
  }

  // ---- Saving and switching.
  protected async save() {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.saveFlow(clean({ ...this.spec()!, id: this.flow()?.id }));
      const made = !this.flow();
      this.took(f);
      this.said.set({});
      this.open.set(null);
      this.quiet();
      if (made) this.router.navigate(['/setup', 'flows', f.id], { replaceUrl: true });
    } catch (e) {
      this.refused(e);
    } finally {
      this.busy.set(false);
    }
  }
  protected async turn(on: boolean) {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.switchFlow(this.flow()!.id, on);
      this.flow.set(f);
      this.toasts.show(on ? `${quote(f.name)} is on, running version ${f.live_version}` : `${quote(f.name)} is off`);
    } catch (e) {
      this.flow.update(f => ({ ...f! }));
      this.refused(e);
      if (!Object.keys(this.said()).length) this.switchSaid.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  // ---- Try it on a record: what each step would do, writing nothing.
  protected async tryOn(hit: Hit | null) {
    this.sample.set(hit ?? undefined);
    this.tried.set(undefined);
    this.triedSaid.set('');
    this.quiet();
    if (!hit) return;
    try {
      this.tried.set(await this.setup.tryFlow(clean(this.spec()!), hit.id));
      this.said.set({});
    } catch (e) {
      this.refused(e);
      this.triedSaid.set(Object.keys(this.said()).length ? 'It can’t be tried until what is marked is put right.' : refusal(e).lines[0].text);
    }
  }
  protected triedAt(i: number) { return this.tried()?.find(d => d.step === i); }

  // ---- Runs.
  protected left(until: string) { return span((new Date(until).getTime() - Date.now()) / 60_000); }
  protected waitsFor(r: Run) {
    const last = r.steps.at(-1);
    if (last?.waiting && last.step === r.next_step) return t('flow.waits_holds', 'Waits until its condition holds, until {when} at most', { when: since(last.waiting) });
    return r.wake_at ? `Waits until ${since(r.wake_at)}` : `${last?.did ?? 'Asked for an answer'}, ${since(last?.at ?? r.started_at)}. It waits for the answer.`;
  }
  /** Where a run's call outside stands now: answered, tried again by itself, held while its address is paused, or given up. */
  protected sentNow(c: NonNullable<Done['sent']>) {
    return t('flow.sent_now', '{state, select, sent {Delivered{tries, plural, one {} other {, on try #}}} waiting {Tried again by itself, next {next}} held {Held: its address is paused} other {Not delivered}}',
      { state: c.state, tries: c.tries, next: c.next_at ? dayTime(c.next_at, true) : '' });
  }
  /** The address a call step calls, by its step in the version the run ran. */
  protected hookOf(r: Run, d: Done) { return this.flow()?.versions?.find(v => v.number === r.version)?.steps[d.step]?.webhook ?? null; }
  /** Why a run started, in words: by hand and whose, the activity and what it said, the promise, the change. */
  protected startedWhy(r: Run) {
    const c = r.cause ?? {}, who = r['started_by.name'] ?? '', o = this.api.object(r.object ?? '');
    if (c.hand) return t('flow.why_hand', 'Run by hand by {who}', { who: who || t('flow.someone', 'someone') });
    if (c.event === 'deleted' || c.event === 'restored') return t('flow.why_binned', '{event, select, deleted {It was deleted} other {It was restored}}{by, select, yes {, by {who}} other {}}.', { event: c.event, by: who ? 'yes' : 'no', who });
    switch (r.trigger) {
      case 'activity': return t('flow.why_activity', '{kind, select, email_in {Mail came in} email_out {Mail went out} call {A call was logged} meeting {A meeting was logged} other {A note was logged}}{said, select, yes {, saying {words}} other {}}{count, plural, =0 {} other {: # such in its days}}.',
        { kind: c.kind ?? '', said: c.words?.length ? 'yes' : 'no', words: list((c.words ?? []).map(w => `“${w}”`)), count: c.count ?? 0 });
      case 'response_time': return t('flow.why_promise', '{metric, select, first_reply {The first reply’s promise} next_reply {The next reply’s promise} other {The resolution’s promise}} {warning, select, yes {warned it was about to break} other {broke}}.', { metric: c.metric ?? '', warning: c.warning ? 'yes' : 'no' });
      case 'form': return t('flow.why_form', 'It came in by a form.');
      case 'date_near': case 'time_of_day': return t('flow.why_clock', 'Its day and hour came.');
      case 'by_hand': return t('flow.why_hand', 'Run by hand by {who}', { who: who || t('flow.someone', 'someone') });
    }
    const fields = (r.changed ?? []).map(f => o?.fields.find(x => x.name === f)?.label ?? f);
    return fields.length ? t('flow.why_changed', '{fields} changed{by, select, yes {, by {who}} other {}}.', { fields: list(fields), by: who ? 'yes' : 'no', who }) : t('flow.why_made', 'It was made{by, select, yes {, by {who}} other {}}.', { by: who ? 'yes' : 'no', who });
  }
  /** A run step by step, one line for each of the flow's steps, as its dots and the rail number them. */
  protected trace(r: Run) {
    return Array.from({ length: r.step_count }, (_, i) => {
      const done = r.steps.filter(d => d.step === i);
      return { done, bad: done.some(d => !!d.error), skip: done.some(d => !!d.did?.startsWith('Skipped')) };
    });
  }
  /** What a step did, with a time it names written as people write one. */
  protected did(d: Done) { return d.held !== undefined ? t('flow.stopped_here', 'Stopped here') : (d.did ?? '').replace(/\d{4}-\d\d-\d\dT[\d:]+Z/, at => when(at)); }
  /** The step a failed run stopped at, opened, with the run's sentence on it. */
  protected fix(r: Run) {
    this.tab.set('steps');
    this.open.set(r.next_step);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.fw-rail .fw-open')[r.next_step]?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
  }
  protected async retry(r: Run) {
    try {
      const again = await this.setup.retryRun(r.id);
      this.runs.update(all => all?.map(x => (x.id === r.id ? again : x)));
      this.toasts.show('Trying it again');
      await this.setup.runNow();
      this.refresh();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

/** A value written the one way, its keys in order, to tell whether two are the same. */
function canon(v: unknown): string {
  return JSON.stringify(v, (_, x) => (x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => a.localeCompare(b))) : x));
}

/** A flow as it is saved and compared: nothing empty that the server would leave out. */
function clean(s: FlowSpec): FlowSpec {
  const tidy = (st: Step): Step => Object.fromEntries(Object.entries(st).filter(([, v]) => v !== undefined && v !== '' && v !== false && v !== 0 && !(typeof v === 'object' && v !== null && !Object.keys(v).length))) as unknown as Step;
  const kept = (v: unknown) => v !== undefined && v !== '' && v !== 0 && v !== false && !(Array.isArray(v) && !v.length);
  return {
    id: s.id, name: s.name.trim(), object: s.object || undefined, trigger: s.trigger, trigger_detail: Object.fromEntries(Object.entries(s.trigger_detail ?? {}).filter(([, v]) => kept(v))), criteria: s.criteria ?? '', steps: (s.steps ?? []).map(tidy),
    runs: s.runs && s.runs !== 'each' ? s.runs : undefined, stop_when: s.stop_when?.trim() ? s.stop_when : undefined, run_by: s.run_by?.length ? s.run_by : undefined,
  };
}
