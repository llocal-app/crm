import { NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, inject, input, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from './api';
import { called, num } from './crm/format';
import { Face, Glyph, Info, Late, Meaning, Tile } from './crm/marks';
import { t } from './i18n';
import { CheckObject, EmptyLink, ImportCheck, ImportPlan, ImportRun, Landed, Noted, Pair, SetupApi, plainName } from './setup-api';
import { sourceIn, sourceOf } from './setup-move-track';

/** A value that is not the same on both sides, and not because the record kept what it had. */
const off = (f: Pair) => !f.is_same && !f.is_kept && !f.is_filled;

/** Of an object's updated rows, those the file held more than once. */
const twiceUpdated = (o: CheckObject) => (o.twice ?? 0) - (o.twice_joined ?? 0);

interface Row { o: CheckObject; kind: 'record' | 'activity' | 'file' | 'setup'; name: string; from: string; there: number; parts: string[]; why: string }

/** Each part of setup a bundle carries: its mark and what people call it. */
const setupParts: Record<string, [Meaning, () => string]> = {
  folder: ['report', () => t('move.setup.folder', 'Report folders')], report: ['report', () => t('move.setup.report', 'Reports')], dashboard: ['dashboard', () => t('move.setup.dashboard', 'Dashboards')],
  dashboard_tile: ['dashboard', () => t('move.setup.dashboard_tile', 'Dashboard tiles')], report_schedule: ['report', () => t('move.setup.report_schedule', 'Report schedules')],
  email_template: ['mail', () => t('move.setup.email_template', 'Templates')], flow: ['flow', () => t('move.setup.flow', 'Flows')], flow_version: ['flow', () => t('move.setup.flow_version', 'Flow versions')],
  _validation_rule: ['rules', () => t('move.setup.rule', 'Validation rules')], score_rule: ['rules', () => t('move.setup.score_rule', 'Scoring rules')], _list_view: ['records', () => t('move.setup.list_view', 'List views')],
  business_hours: ['calendar', () => t('move.setup.business_hours', 'Business hours')], business_hours_interval: ['calendar', () => t('move.setup.hours', 'Working hours')], holiday: ['calendar', () => t('move.setup.holiday', 'Holidays')],
  sla_policy: ['promise', () => t('move.setup.sla', 'Response times')], macro: ['reply', () => t('move.setup.macro', 'Saved replies')], object_access: ['internal', () => t('move.setup.object_access', 'Object access')],
  field_access: ['internal', () => t('move.setup.field_access', 'Field access')], team_object: ['people', () => t('move.setup.team_object', 'Teams’ objects')], setup_audit: ['setup', () => t('move.setup.audit', 'Audit trail')],
  field_history: ['history', () => t('move.setup.history', 'Field history')],
};

/**
 * The proof. Every object counted there and here, side by side, with how each row landed; every
 * money field's total and the open pipeline stage by stage, to the cent; a record read back and
 * held to the line it came from, field by field; who has whose records; and each row that needs
 * a look, with why. A trial shows the same counts as what would be.
 */
@Component({
  selector: 'app-move-check',
  styleUrls: ['./crm/import.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, Info, Late, NgTemplateOutlet, RouterLink, Tile],
  template: `
    @let ch = check();
    @let r = run();
    <section class="card mv-ledger" id="counted" [attr.aria-label]="t('move.counted', 'Counted')">
      <h2>{{ ch.is_trial ? t('move.counted.trial', 'What would come across') : t('move.counted', 'Counted') }}</h2>
      <ul class="mv-tw">
        <li class="mv-hd"><span></span><b>{{ sourceOf(r) }}</b><b>{{ t('move.here', 'This CRM') }}</b><span></span></li>
        @for (x of records(); track x.o.source) {<ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: x }" />}
        @if (records().length > 1) {
          <li class="mv-sumrow"><span>{{ t('move.counted.records', 'Records') }}</span><b class="n">{{ num(ch.total) }}</b><b class="n">{{ num(ch.records) }}</b>@if (!recordsLook()) {<crm-i m="done" [s]="14" [b]="true" />} @else {<crm-i m="failed" [s]="14" />}</li>
        }
        @if (others().length) {<li class="mv-and">{{ t('move.counted.with', 'And with them') }}</li>}
        @for (x of others(); track x.o.source) {<ng-container [ngTemplateOutlet]="row" [ngTemplateOutletContext]="{ $implicit: x }" />}
      </ul>
      @if (leftOut().length) {<p class="meta">{{ t('move.counted.left_out', 'Left out by the mapping: {what}.', { what: leftOut().join(', ') }) }}</p>}
      @if (ch.is_trial) {<p class="meta">{{ t('move.trial.kept', 'A trial keeps no record.') }}</p>}
      <!-- The links left empty, named a press away: each row, its field, and what it pointed at. -->
      @if (ch.empty_lookups) {
        <p class="meta mv-empties">{{ ch.is_trial ? t('move.trial.links', '{n, plural, one {# link would be left empty} other {# links would be left empty}}, pointing at what doesn’t come.', { n: ch.empty_lookups }) : t('move.links_empty', '{n, plural, one {# link was left empty} other {# links were left empty}}: what they point at didn’t come.', { n: ch.empty_lookups }) }}
          <button type="button" class="btn quiet small" [attr.aria-expanded]="!!empties()" (click)="emptiesOpen()">{{ empties() ? t('move.list.close', 'Close the list') : t('move.links.which', 'Which ones') }}<crm-i [m]="empties() ? 'folds' : 'opens'" [s]="14" /></button></p>
        @if (empties(); as links) {
          <ul class="mv-rowlist mv-emptylist" [attr.aria-label]="t('move.links.list', 'The links left empty')">
            @for (y of links; track y.source_object + y.source_id + y.field) {
              <li>@if (y.record_id && !ch.is_trial && objectOf(y.source_object); as o) {<a [routerLink]="['/o', o, y.record_id]"><b>{{ y.name || y.source_id }}</b></a>} @else {<b>{{ y.name || y.source_id }}</b>}
                <span class="meta">{{ t('move.links.one', '{field}: {to}, which doesn’t come', { field: y.field, to: y.to }) }}</span></li>
            }
          </ul>
        }
      }
    </section>

    <ng-template #row let-x>
      <li [class.off]="x.o.look > 0" [class.with]="x.kind !== 'record'">
        <span class="mv-what">
          @if (x.kind === 'record') {<crm-tile [object]="x.o.object" size="xs" />} @else {<crm-i [m]="x.kind === 'file' ? 'attach' : x.kind === 'activity' ? 'note' : setupGlyph(x.o.source)" [s]="16" />}
          <span class="mv-src"><b>{{ x.name }}</b><span class="meta">@if (x.from) {<span>{{ x.from }}</span>}@for (k of x.parts; track k) {<span>{{ k }}</span>}</span></span>
        </span>
        <b class="n">{{ num(x.there) }}</b><b class="n">{{ num(x.kind === 'record' ? x.o.records : x.o.came) }}</b>
        @if (x.o.look > 0) {<crm-i m="failed" [s]="14" />} @else {<crm-i m="done" [s]="14" [b]="true" />}
        @if (x.why) {<span class="mv-why">{{ x.why }}</span>}
        @if (x.kind !== 'setup' && x.there) {<button type="button" class="btn quiet small mv-list" [attr.aria-expanded]="listing() === x.o.source" (click)="list(x.o.source)">{{ listing() === x.o.source ? t('move.list.close', 'Close the list') : t('move.list.open', 'List them, one by one') }}<crm-i m="opens" [s]="14" /></button>}
        @if (listing() === x.o.source) {
          <ul class="mv-rowlist" [attr.aria-label]="t('move.list.of', 'Each of {what}', { what: x.name })">
            @for (y of listed(); track y.row) {
              <li>@if (y.record_id && y.state !== 'refused' && !ch.is_trial && x.kind === 'record') {<a [routerLink]="['/o', x.o.object, y.record_id]"><b>{{ y.name || y.source_id }}</b></a>} @else {<b>{{ y.name || y.source_id }}</b>}
                <span class="meta">{{ landedAs(y.state, !!ch.is_trial) }}</span><crm-info [text]="thereId(y.source_id)" /></li>
            }
            @if (more()) {<li><button type="button" class="btn quiet small" (click)="list(x.o.source, true)">{{ t('move.list.more', 'The next hundred') }}</button></li>}
          </ul>
        }
      </li>
    </ng-template>

    @if (!ch.is_trial && (ch.pipeline?.length || ch.sums?.length)) {
      <div class="mv-sides">
        @if (ch.pipeline?.length) {
          <section class="card" [attr.aria-label]="t('move.pipeline', 'Open pipeline')"><h2>{{ t('move.pipeline', 'Open pipeline') }}<crm-info [text]="t('move.pipeline.info', 'Each open stage’s amount there and here, over what came across, to the cent.')" /></h2>
            <ul class="mv-tw"><li class="mv-hd"><span></span><b>{{ sourceOf(r) }}</b><b>{{ t('move.here', 'This CRM') }}</b><span></span></li>
              @for (s of ch.pipeline; track s.object + s.stage) {<li [class.off]="s.there !== s.here"><span>{{ s.stage }}<span class="meta mv-n">{{ t('move.pipeline.deals', '{n, plural, one {# deal} other {# deals}}', { n: s.count }) }}</span></span><b class="n">{{ cash(s.there) }}</b><b class="n">{{ cash(s.here) }}</b>@if (s.there === s.here) {<crm-i m="done" [s]="14" [b]="true" />} @else {<crm-i m="failed" [s]="14" />}</li>}
              @if (ch.pipeline!.length > 1) {<li class="mv-sumrow"><span>{{ t('move.pipeline.open', 'All open') }}</span><b class="n">{{ cash(sum(ch.pipeline!, 'there')) }}</b><b class="n">{{ cash(sum(ch.pipeline!, 'here')) }}</b>@if (sum(ch.pipeline!, 'there') === sum(ch.pipeline!, 'here')) {<crm-i m="done" [s]="14" [b]="true" />} @else {<crm-i m="failed" [s]="14" />}</li>}
            </ul>
          </section>
        }
        @if (ch.sums?.length) {
          <section class="card" [attr.aria-label]="t('move.totals', 'Money, in total')"><h2>{{ t('move.totals', 'Money, in total') }}<crm-info [text]="t('move.totals.info', 'Every money field added up over the records that came across, on both sides.')" /></h2>
            <ul class="mv-tw"><li class="mv-hd"><span></span><b>{{ sourceOf(r) }}</b><b>{{ t('move.here', 'This CRM') }}</b><span></span></li>
              @for (s of ch.sums; track s.object + s.field) {<li [class.off]="s.there !== s.here"><span>{{ s.label }}<span class="meta mv-n">{{ label(s.object) }}</span></span><b class="n">{{ cash(s.there) }}</b><b class="n">{{ cash(s.here) }}</b>@if (s.there === s.here) {<crm-i m="done" [s]="14" [b]="true" />} @else {<crm-i m="failed" [s]="14" />}</li>}
            </ul>
          </section>
        }
      </div>
    }

    @if (sample(); as s) {
      <section class="card" [attr.aria-label]="t('move.sample', 'A record, side by side')">
        <h2>{{ t('move.sample', 'A record, side by side') }}<crm-info [text]="t('move.sample.info', 'A record read back from this CRM and held, field by field, to the line it came from.')" /></h2>
        <p class="mv-who"><crm-tile [object]="s.object" size="xs" /><b>{{ called(s.name) || label(s.object) }}</b><span class="meta">{{ one(s.object) }}</span>
          <span class="mv-acts"><a class="btn quiet small" [routerLink]="['/o', s.object, s.record_id]">{{ t('move.sample.open', 'Open it') }}<crm-i m="go" [s]="14" /></a>
            @if (ch.samples!.length > 1) {<button type="button" class="btn quiet small" (click)="at.set(at() + 1)"><crm-i m="refresh" [s]="16" />{{ t('move.sample.another', 'Another of {n} samples', { n: num(ch.samples!.length) }) }}</button>}</span></p>
        <ul class="mv-pair">
          <li class="mv-hd"><span class="lb"></span><span>{{ sourceOf(r) }}</span><span>{{ t('move.here', 'This CRM') }}</span><span></span></li>
          @for (f of s.fields; track f.field) {
            <li [class.off]="off(f)"><span class="lb">{{ f.label }}</span><span>{{ shown(f.there, s.object, f.field) }}@if (f.there_id) {<crm-info [text]="thereId(f.there_id)" />}</span><span>{{ shown(f.here, s.object, f.field) }}@if (f.is_kept) {<span class="meta mv-keptnote">{{ t('move.sample.kept', 'kept, as it was here') }}</span>} @else if (f.is_filled) {<span class="meta mv-keptnote">{{ t('move.sample.filled', 'filled here, as there was none') }}</span>}</span>@if (!off(f)) {<crm-i m="done" [s]="14" [b]="true" />} @else {<crm-i m="failed" [s]="14" />}</li>
          }
        </ul>
        <p class="meta mv-kept">{{ t('move.sample.id', 'Its id in {source} stays on the record, so a second run finds it.', { source: sourceIn(r) }) }}&nbsp;<crm-info [text]="thereId(s.source_id)" /></p>
      </section>
    }

    @if (!ch.is_trial && people().length) {
      <section class="card" [attr.aria-label]="t('move.owners', 'Whose records')">
        <h2>{{ t('move.owners', 'Whose records') }}<span class="meta">{{ t('move.owners.matched', '{n} of {of} matched to a person here', { n: ch.owners.matched, of: ch.owners.of }) }}</span></h2>
        <ul class="mv-own">
          @for (u of people(); track u.source) {
            <li><crm-face [name]="u.name || u.email" size="sm" /><span class="mv-src"><b>{{ u.name || u.email }}</b><span class="meta">@if (u.to) {{{ u.is_matched ? (u.matched_by === 'name' ? t('move.owners.by_name', 'Matched by name') : t('move.owners.same', 'Matched by email')) : t('move.owners.given', 'Theirs went to {name}', { name: api.people().get(u.to) ?? '' }) }}} @else {{{ t('move.owners.waits', 'Not here yet: their records wait under their name until they join') }}}</span></span>
              @if (u.to) {<crm-i m="done" [s]="14" [b]="true" />} @else if (r.state === 'done') {
                <select class="mv-hand" [attr.aria-label]="t('move.people.who', 'Who has {name}’s records', { name: u.name || u.email })" [disabled]="handing()" (change)="hand(u.source, +$any($event.target).value)">
                  <option value="0" selected>{{ t('move.owners.hand', 'Hand to someone here') }}</option>
                  @for (pp of here(); track pp[0]) {<option [value]="pp[0]">{{ t('move.people.hand_to', 'Hand to {name}', { name: pp[1] }) }}</option>}
                </select>
              } @else {<crm-i m="wait" [s]="14" />}</li>
          }
        </ul>
      </section>
    }

    @if (ch.look > 0 || ch.refused?.length || ch.differ > 0) {
      <section class="card" id="look" [attr.aria-label]="t('move.look', 'Needs a look')">
          <h2>{{ t('move.look', 'Needs a look') }}<span class="meta">{{ num(ch.look + ch.differ) }}</span><span class="grow"></span>
            @if (refusedCount()) {<a class="btn quiet small" [href]="'/api/setup/imports/' + r.id + '/refused.csv'" download><crm-i m="export" [s]="16" />{{ t('move.look.csv', 'All {n} as CSV', { n: num(refusedCount()) }) }}</a>}</h2>
          <ul class="mv-look">
            @for (x of short(); track x.o.source) {<li><span class="mv-src"><b>{{ x.name }}</b><span>{{ x.from }}</span></span><span>{{ x.why }}</span></li>}
            @for (n of ch.refused; track n.object + n.source_id) {
              <li [class.open]="fixing() === n.source_id">
                <span class="mv-src"><span class="mv-nm">@if (n.fields?.length && r.state !== 'undone') {<button type="button" class="mv-fixit" [attr.aria-expanded]="fixing() === n.source_id" (click)="fix(n)"><b>{{ n.name || sourceLabel(n.object) }}</b><crm-i m="edit" [s]="14" /></button>} @else {<b>{{ n.name || sourceLabel(n.object) }}</b>}<crm-info [text]="thereId(n.source_id)" /></span><span>{{ sourceLabel(n.object) }}</span></span>
                <span>{{ n.note }}</span>
                @if (fixing() === n.source_id) {
                  <form class="mv-putright" (submit)="$event.preventDefault(); retry(n)" [attr.aria-label]="t('move.fix.form', 'Put {name} right', { name: n.name || n.source_id })">
                    @for (f of n.fields; track f) {
                      <label><span>{{ api.field(n.to!, f)?.label ?? f }}</span>
                        @if (choices(n.to!, f); as values) {
                          <select [value]="given()[f] ?? ''" (change)="put(f, $any($event.target).value)"><option value="">{{ t('move.fix.pick', 'Pick one') }}</option>@for (v of values; track v.value) {<option [value]="v.value" [selected]="given()[f] === v.value">{{ v.label }}</option>}</select>
                        } @else {<input type="text" [value]="given()[f] ?? ''" (input)="put(f, $any($event.target).value)" />}
                      </label>
                    }
                    @if (fixFailed()) {<crm-late>{{ fixFailed() }}</crm-late>}
                    <div class="mv-act"><button type="submit" class="btn primary small" [disabled]="trying()"><crm-i m="refresh" [s]="16" />{{ ch.is_trial ? t('move.fix.try', 'Try it again') : t('move.fix.bring', 'Bring it across') }}</button><button type="button" class="btn quiet small" (click)="fixing.set('')">{{ t('common.cancel', 'Cancel') }}</button></div>
                  </form>
                }
              </li>
            }
            @for (d of differs(); track $index) {<li><span class="mv-src"><b>{{ d.name }}</b><span>{{ d.of }}</span></span><span>{{ t('move.differs.what', '{field}: {there} in {source}, {here} here', { field: d.label, there: d.there, source: sourceIn(r), here: d.here }) }}</span></li>}
          </ul>
          @if (refusedCount() > (ch.refused?.length ?? 0)) {<p class="meta">{{ t('move.look.first', 'The first {n} are here; the CSV has every one.', { n: ch.refused!.length }) }}</p>}
      </section>
    }
    @if (ch.changes?.length) {
      <section class="card" id="changed" [attr.aria-label]="t('move.changed', 'Already here, changed')">
        <h2>{{ ch.is_trial ? t('move.changed.trial', 'Already here, would change') : t('move.changed', 'Already here, changed') }}<span class="meta">{{ num(ch.changed ?? ch.changes!.length) }}</span>
          <crm-info [text]="t('move.changed.info', 'Records that were here before the move, and what it wrote in them: what each had, and what it has now. Undo puts them back.')" /></h2>
        <ul class="mv-changes">
          @for (c of ch.changes; track c.source + c.source_id) {
            <li><span class="mv-who">@if (api.object(c.object)) {<crm-tile [object]="c.object" size="xs" />}@if (c.record_id && !ch.is_trial) {<a [routerLink]="['/o', c.object, c.record_id]"><b>{{ c.name || c.source_id }}</b></a>} @else {<b>{{ c.name || c.source_id }}</b>}</span>
              <ul class="mv-pair">@for (f of c.fields; track f.field) {<li><span class="lb">{{ f.label }}</span><span class="mv-was">{{ shown(f.there, c.object, f.field) }}</span><crm-i m="then" [s]="14" /><span>{{ shown(f.here, c.object, f.field) }}</span></li>}</ul></li>
          }
        </ul>
        @if ((ch.changed ?? 0) > ch.changes!.length) {<p class="meta">{{ t('move.changed.first', 'The first {n} are here.', { n: ch.changes!.length }) }}</p>}
      </section>
    }
    @if (ch.merged?.length) {
      <section class="card" [attr.aria-label]="t('move.joined', 'Joined to another record')">
          <h2>{{ ch.is_trial ? t('move.joined.trial', 'Would join another record') : t('move.joined', 'Joined to another record') }}<span class="meta">{{ num(joined()) }}</span><crm-info [text]="t('move.joined.info', 'Two rows with one email are one person here, a lead converted there joins the contact it became, and an account you said is the same takes what it lacks. Nothing is lost: the row’s id there stays on the record it joined.')" /></h2>
          <ul class="mv-look">@for (n of ch.merged; track n.object + n.source_id) {<li><span class="mv-src"><span class="mv-nm"><b>{{ n.name || sourceLabel(n.object) }}</b><crm-info [text]="thereId(n.source_id)" /></span><span>{{ sourceLabel(n.object) }}</span></span><span>{{ n.note }}</span></li>}</ul>
          @if (joined() > ch.merged!.length) {<p class="meta">{{ t('move.look.first_joined', 'The first {n} are here; each object’s own list, above, has every one.', { n: num(ch.merged!.length) }) }}</p>}
      </section>
    }
  `,
})
export class MoveCheck {
  readonly check = input.required<ImportCheck>();
  readonly plan = input.required<ImportPlan>();
  readonly run = input.required<ImportRun>();
  /** The check worked out again: a refused row was put right. */
  readonly recounted = output<ImportCheck>();
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly listing = signal('');
  /** The links left empty, once asked for. */
  protected readonly empties = signal<EmptyLink[] | undefined>(undefined);
  protected readonly listed = signal<Landed[]>([]);
  protected readonly more = signal(false);
  protected readonly fixing = signal('');
  protected readonly given = signal<Record<string, string>>({});
  protected readonly fixFailed = signal('');
  protected readonly trying = signal(false);
  protected readonly t = t;
  protected readonly num = num;
  protected readonly called = called;
  protected readonly sourceOf = sourceOf;
  protected readonly sourceIn = sourceIn;
  protected readonly at = signal(0);
  /** The samples, those with a value that differs first: what a person looks for is what they see. */
  private readonly samples = computed(() => [...(this.check().samples ?? [])].sort((a, b) => +b.fields.some(off) - +a.fields.some(off)));
  protected readonly sample = computed(() => {
    const s = this.samples();
    return s.length ? s[this.at() % s.length] : undefined;
  });
  /** Every value that differs, each by its record and field: as many as the check counts. */
  protected readonly differs = computed(() => {
    const ch = this.check(), out: { name: string; of: string; label: string; there: string; here: string }[] = [];
    for (const s of ch.samples ?? []) for (const f of s.fields.filter(off)) out.push({ name: called(s.name) || this.label(s.object), of: this.one(s.object), label: f.label, there: this.shown(f.there, s.object, f.field), here: this.shown(f.here, s.object, f.field) });
    for (const s of ch.sums ?? []) if (s.there !== s.here) out.push({ name: this.label(s.object), of: t('move.totals', 'Money, in total'), label: s.label, there: this.cash(s.there), here: this.cash(s.here) });
    for (const s of ch.pipeline ?? []) if (s.there !== s.here) out.push({ name: s.stage, of: t('move.pipeline', 'Open pipeline'), label: this.label(s.object), there: this.cash(s.there), here: this.cash(s.here) });
    return out;
  });
  protected readonly recordsLook = computed(() => this.records().reduce((n, x) => n + x.o.look, 0));
  protected readonly people = computed(() => (this.plan().mapping?.users ?? []).filter(u => !u.is_team));
  protected readonly here = computed(() => [...this.api.people()]);
  /** Every row that joined another record, as the counts above say: the list names the first of them. */
  protected readonly joined = computed(() => Math.max(this.check().merged?.length ?? 0, this.check().objects.reduce((n, o) => n + o.merged + twiceUpdated(o), 0)));
  protected readonly handing = signal(false);
  protected readonly off = off;
  /** What came, a row an object: records first, then what came with them. */
  protected readonly rows = computed<Row[]>(() => {
    const trial = !!this.check().is_trial, order = { record: 0, activity: 1, file: 2, setup: 3 };
    return this.check().objects.filter(o => o.object && (o.said || o.rows || o.came)).map(o => {
      const kind: Row['kind'] = o.object === 'activity' || o.object === 'file' || o.object === 'setup' ? o.object : 'record';
      const there = Math.max(o.said, o.rows), part = (n: number, said: string) => (n ? [said] : []);
      const parts = kind === 'setup' ? [] : [
        ...part(o.made, trial ? t('move.part.made_trial', '{n} would be new', { n: o.made }) : t('move.part.made', '{n} new', { n: o.made })),
        ...part(o.updated - twiceUpdated(o), trial ? t('move.part.changed_trial', '{n} here would change', { n: o.updated - twiceUpdated(o) }) : t('move.part.changed', '{n} here changed', { n: o.updated - twiceUpdated(o) })), ...part(o.unchanged, t('move.part.unchanged', '{n} as they were', { n: o.unchanged })),
        ...part(o.merged - (o.twice_joined ?? 0), trial ? t('move.part.merged_trial', '{n} would be joined', { n: o.merged - (o.twice_joined ?? 0) }) : t('move.part.merged', '{n} joined', { n: o.merged - (o.twice_joined ?? 0) })), ...part(o.twice ?? 0, t('move.part.twice', '{n} in the file twice', { n: o.twice ?? 0 })), ...part(o.skipped, t('move.part.skipped', '{n} left as here', { n: o.skipped })),
        ...part(o.refused, trial ? t('move.part.refused_trial', '{n} would be refused', { n: o.refused }) : t('move.part.refused', '{n} refused', { n: o.refused })),
        ...part(this.run().kind === 'zendesk' && o.source === 'tickets' && o.said && o.rows > o.said ? o.rows - o.said : 0, t('move.part.archived', '{n} archived there, which Zendesk’s count leaves out', { n: o.rows - o.said }))];
      return { o, kind, name: kind === 'setup' ? this.setupLabel(o.source) : this.label(o.object), from: kind === 'setup' ? t('move.in_setup', 'in Setup') : t('move.from_what', 'from {what}', { what: this.sourceLabel(o.source) }), there, parts, why: this.why(o) };
    }).sort((a, b) => order[a.kind] - order[b.kind]);
  });
  protected readonly records = computed(() => this.rows().filter(x => x.kind === 'record'));
  protected readonly others = computed(() => this.rows().filter(x => x.kind !== 'record'));
  /** The objects whose file held fewer rows than their source counted. */
  protected readonly short = computed(() => this.rows().filter(x => x.o.said > x.o.rows));
  protected readonly leftOut = computed(() => this.check().objects.filter(o => !o.object && Math.max(o.said, o.rows) > 0).map(o => this.sourceLabel(o.source)));
  protected readonly refusedCount = computed(() => this.check().objects.reduce((n, o) => n + o.refused, 0));

  protected async emptiesOpen() {
    if (this.empties()) return this.empties.set(undefined);
    this.empties.set(await this.setup.emptyLinks(this.run().id));
  }
  /** The object here a row there became, where it is a record's. */
  protected objectOf(source: string) { const to = this.plan().mapping?.objects?.find(o => o.source === source)?.to; return to && this.api.object(to)?.kind === 'record' ? to : undefined; }
  /** One press lists an object's rows, record by record; the next hundred follow on. */
  protected async list(source: string, next = false) {
    if (!next && this.listing() === source) return this.listing.set('');
    const after = next ? this.listed().at(-1)?.row ?? 0 : 0;
    if (!next) this.listed.set([]);
    this.listing.set(source);
    const rows = await this.setup.rows(this.run().id, source, after);
    this.listed.set(next ? [...this.listed(), ...rows] : rows);
    this.more.set(rows.length === 100);
  }
  protected landedAs(state: string, trial: boolean) {
    switch (state) {
      case 'made': return trial ? t('move.as.made_trial', 'Would be new') : t('move.as.made', 'New');
      case 'updated': return trial ? t('move.as.updated_trial', 'Would change one here') : t('move.as.updated', 'Changed one here');
      case 'unchanged': return t('move.as.unchanged', 'As it was');
      case 'merged': return trial ? t('move.as.merged_trial', 'Would join another') : t('move.as.merged', 'Joined another');
      case 'skipped': return t('move.as.skipped', 'Left as here');
      default: return trial ? t('move.as.refused_trial', 'Would be refused') : t('move.as.refused', 'Refused');
    }
  }
  /** A refused row opens to the fields its refusal names, filled with what it has. */
  protected fix(n: Noted) {
    this.fixFailed.set('');
    if (this.fixing() === n.source_id) return this.fixing.set('');
    this.given.set(Object.fromEntries((n.fields ?? []).map(f => [f, String(n.values?.[f] ?? '')])));
    this.fixing.set(n.source_id);
  }
  protected put(field: string, value: string) { this.given.update(g => ({ ...g, [field]: value })); }
  protected choices(object: string, field: string) { const f = this.api.field(object, field); return f?.type === 'picklist' ? (f.values ?? []).filter(v => v.is_active) : undefined; }
  protected async retry(n: Noted) {
    this.trying.set(true);
    this.fixFailed.set('');
    try {
      this.recounted.emit(await this.setup.retryRow(this.run().id, n, this.given()));
      const still = this.check().refused?.find(x => x.object === n.object && x.source_id === n.source_id);
      if (still) this.fixFailed.set(still.note);
      else this.fixing.set('');
    } catch (e) {
      this.fixFailed.set(refusal(e).lines[0].text);
    } finally {
      this.trying.set(false);
    }
  }
  /** Why an object is short of what the source said, in a sentence under its line. */
  private why(o: CheckObject): string {
    if (o.look <= 0) return '';
    if (o.said > o.rows) return t('move.why.short', 'It holds {rows} of the {said} that {source} counted: {n, plural, one {# never arrived} other {# never arrived}}.', { rows: num(o.rows), said: num(o.said), source: sourceIn(this.run()), n: o.said - o.rows });
    if (o.refused && this.check().is_trial) return t('move.why.refused_trial', '{n, plural, one {# would be refused} other {# would be refused}}: each is listed below with why.', { n: o.refused });
    if (o.refused) return t('move.why.refused', '{n, plural, one {# was refused} other {# were refused}}: each is listed below with why.', { n: o.refused });
    return t('move.why.gone', '{n, plural, one {# is no longer here} other {# are no longer here}}: removed since the move.', { n: o.look });
  }
  protected sum(rows: { there: number; here: number }[], side: 'there' | 'here') { return rows.reduce((n, s) => n + s[side], 0); }
  protected setupGlyph(source: string): Meaning { return setupParts[source.replace('setup/', '')]?.[0] ?? 'setup'; }
  protected setupLabel(source: string) { const part = source.replace('setup/', ''); return setupParts[part]?.[1]() ?? plainName(part); }
  protected thereId(id: string) {
    const line = this.run().kind === 'spreadsheet' && /^row (\d+)/.exec(id);
    return line ? t('move.there_line', 'Line {n} of the spreadsheet: a second file finds it by its email or its name, not by this line', { n: line[1] }) : t('move.there_id', 'Its id in {source}: {id}', { source: sourceIn(this.run()), id });
  }
  /** A person there who isn't here handed to someone who is: what waited under their name is theirs now. */
  protected async hand(person: string, to: number) {
    if (!to) return;
    this.handing.set(true);
    try {
      await this.setup.handWaiting(this.run().id, person, to);
      this.recounted.emit(await this.setup.importCheck(this.run().id));
    } catch (e) {
      this.fixFailed.set(refusal(e).lines[0].text);
    } finally {
      this.handing.set(false);
    }
  }
  /** An object there by what it is called there: its label in the mapping, else its name said plainly. */
  protected sourceLabel(source: string) { const o = this.plan().mapping?.objects?.find(x => x.source === source); return o?.plural || o?.label || plainName(source); }
  protected label(object: string) { return this.api.object(object)?.plural_label ?? (object === 'activity' ? t('move.activities', 'Activities') : object === 'file' ? t('move.files', 'Files') : object); }
  protected one(object: string) { return this.api.object(object)?.label ?? object; }
  /** Money exactly: an auditor's figure is to the cent. */
  protected cash(n: number) { return this.api.money(n, true); }
  /** A value as people read it: money, given on both sides in whole units, as money; yes or no in words. */
  protected shown(v: unknown, object: string, field: string) {
    if (v == null || v === '') return '—';
    if (typeof v === 'boolean') return v ? t('move.yes', 'Yes') : t('move.no', 'No');
    const digits = this.api.cat()?.company.currency_digits ?? 2;
    if (this.api.field(object, field)?.type === 'currency' && !isNaN(Number(v))) return this.cash(Math.round(Number(v) * 10 ** digits));
    return String(v);
  }
}
