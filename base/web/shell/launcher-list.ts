import { Component, ViewEncapsulation, inject } from '@angular/core';
import { Api, Hit, Place } from '../api';
import { called } from '../format';
import { t } from '../i18n';
import { Launcher } from './launcher';
import { Glyph, Key, Meaning, StageMark, Tile } from '../marks/marks';
import { Match } from '../marks/match';
import { Shell } from './shell';

/** What each place is, in a line, and its glyph: said under the chosen row, in the person's language. */
const about: Record<string, [Meaning, () => string]> = {
  home: ['home', () => t('launcher.about.home', 'Your day')],
  sales: ['crm', () => t('launcher.about.sales', 'Leads, accounts and opportunities')],
  service: ['crm', () => t('launcher.about.service', 'Cases and customers')],
  setup: ['setup', () => t('launcher.about.setup', 'Make the CRM yours')],
  bin: ['bin', () => t('launcher.about.bin', 'What was deleted, to restore')],
  llocal: ['people', () => t('launcher.about.people', 'Add people and give them roles')],
  people: ['people', () => t('launcher.about.people_setup', 'Who may open the CRM, and what each may do')],
  person: ['person', () => t('launcher.about.person', 'What they may do, and why')],
  objects: ['objects', () => t('launcher.about.objects', 'Every object and its fields')],
  fields: ['objects', () => t('launcher.about.fields', 'Object Manager · what a record holds')],
  sections: ['objects', () => t('launcher.about.sections', 'Object Manager · how a record is laid out')],
  columns: ['columns', () => t('launcher.about.columns', 'Object Manager · what a list shows')],
  rules: ['rules', () => t('launcher.about.rules', 'Object Manager · stop a save that breaks a rule')],
  access: ['access', () => t('launcher.about.access', 'What each role may do')],
  flows: ['flow', () => t('launcher.about.flows', 'What the CRM does by itself')],
  pipelines: ['adjust', () => t('launcher.about.pipelines', 'What each stage needs')],
  forecast: ['chart-bars', () => t('launcher.about.forecast', 'Won and committed against the quota')],
  calendar: ['calendar', () => t('launcher.about.calendar', 'Your day, week and month')],
  joined: ['chat', () => t('launcher.about.joined', 'Mail, Slack, Teams and Zoom, and who sets them up')],
  company: ['company', () => t('launcher.about.company', 'Name, currency, time zone and hours')],
  hours: ['date', () => t('launcher.about.hours', 'Each team’s hours and holidays, in its own time zone')],
  storage: ['doc', () => t('launcher.about.storage', 'How much room is used')],
  audit: ['history', () => t('launcher.about.audit', 'Who changed which setting, and when')],
  scoring: ['chart-bars', () => t('launcher.about.scoring', 'Points that rank your leads')],
  forms: ['web', () => t('launcher.about.forms', 'A form on your site that makes leads')],
  import: ['records', () => t('launcher.about.import', 'Bring records in from another system or a sheet')],
  export: ['export', () => t('launcher.about.export', 'Everything, as a bundle or CSV files')],
  about: ['info', () => t('launcher.about.about', 'This CRM and its version')],
  'company-data': ['agent', () => t('launcher.about.company_data', 'What your agent filled in, run by run')],
};

/** What "Search or go to" lists under its field: the places, then the records. Fetched once the first screen is drawn. */
@Component({
  selector: 'crm-launcher-list',
  imports: [Glyph, Key, Match, StageMark, Tile],
  host: { class: 'launchw' },
  styleUrl: './launcher.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @if (l.open()) {
      <button type="button" class="gcancel only-phone" (click)="l.close()">{{ t('common.cancel', 'Cancel') }}</button>
      <div class="lscrim" (click)="l.close()"></div>
      <div class="launcher pop" id="launcher" role="listbox" [attr.aria-label]="l.q() ? t('launcher.results', 'Results for {q}', { q: l.q() }) : t('launcher.recent', 'Recent')">
        @if (l.places().length) {
          <p class="l-h">{{ t('launcher.go_to', 'Go to') }}</p>
          @for (p of l.places(); track p.kind + p.name) {
            @let i = l.rows().indexOf(rowOf(p));
            <a class="opt" role="option" [class.on]="i === l.at()" [attr.aria-selected]="i === l.at()" [attr.href]="href(p)" [attr.target]="p.kind === 'people' ? '_blank' : null" (click)="l.go($event, { place: p })" (pointermove)="l.at.set(i)">
              @if (p.kind === 'object') {
                <crm-tile [object]="p.name" />
              } @else if (p.name === 'pipelines') {
                <span class="lg"><crm-stage [n]="4" /></span>
              } @else {
                <span class="lg"><crm-i [m]="glyph(p)" /></span>
              }
              <span><span class="t"><crm-match [text]="p.label" [q]="l.q()" />@if (p.kind === 'people') {<crm-i m="out" [s]="12" [b]="true" />}</span>@if ((i === l.at() || p.says) && line(p)) {<span class="m">{{ line(p) }}</span>}</span>
              @if (p.also?.length) {
                <span class="alias">@for (a of p.also!.slice(0, 2); track a) {{{ $first ? '' : ', ' }}<crm-match [text]="a" [q]="l.q()" />}@if (p.also!.length > 2) { <b>+{{ p.also!.length - 2 }}</b>}</span>
              }
              @if (i === l.at()) {<crm-key>↵</crm-key>}
            </a>
          }
        }
        @if (l.hits().length) {
          <p class="l-h">{{ l.q() ? t('launcher.records', 'Records') : t('launcher.recent', 'Recent') }}</p>
          @for (h of l.hits(); track h.id) {
            @let i = l.rows().indexOf(rowOf(h));
            <a class="opt" role="option" [class.on]="i === l.at()" [attr.aria-selected]="i === l.at()" [attr.href]="'/o/' + h.object + '/' + h.id" (click)="l.go($event, { hit: h })" (pointermove)="l.at.set(i)">
              <crm-tile [object]="h.object" />
              <span><span class="t"><crm-match [text]="h.title || called(h.name)" [q]="l.q()" /></span><span class="m keep">{{ api.object(h.object)?.label }}{{ h.title && ' · ' + called(h.name) }}</span></span>
              @if (i === l.at()) {<crm-key>↵</crm-key>}
            </a>
          }
        }
        @if (l.q() && !l.rows().length && !l.waiting()) {
          <p class="l-none">{{ t('launcher.none', 'Nothing called “{q}”.', { q: l.q() }) }}</p>
        } @else if (!l.q() && !l.rows().length) {
          <p class="l-none">{{ t('launcher.empty', 'Type a name, a place, or what it was called where you came from.') }}</p>
        }
        @if (l.q()) {
          <a class="l-all" [attr.href]="'/search?q=' + l.q()" (click)="l.all($event)">{{ t('launcher.all', 'All results') }}<crm-i m="go" [s]="14" [b]="true" /></a>
        }
      </div>
    }
  `,
})
export class LauncherList {
  protected readonly l = inject(Launcher);
  protected readonly api = inject(Api);
  protected readonly called = called;
  protected readonly t = t;
  private readonly shell = inject(Shell);

  protected rowOf(x: Place | Hit) {
    return this.l.rows().find(r => r.place === x || r.hit === x)!;
  }
  private about(p: Place) { return p.kind === 'person' ? 'person' : p.kind === 'people' ? 'llocal' : p.name; }
  protected glyph(p: Place): Meaning { return about[this.about(p)]?.[0] ?? 'go'; }
  protected line(p: Place) { return p.says ?? (p.kind === 'object' ? '' : (about[this.about(p)]?.[1]() ?? '')); }
  protected href(p: Place) { return this.shell.address(p); }
}
