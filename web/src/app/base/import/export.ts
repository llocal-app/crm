import { Component, ViewEncapsulation, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../api';
import { Glyph } from '../marks/marks';
import { t } from '../i18n';

/**
 * Export: everything the company has, in the two shapes that leave: the bundle this CRM (or
 * another of its kind) reads back whole, and a zip of CSV files a spreadsheet opens. Each says
 * what it carries and what it does not. Each streams as it is read, so a large company's
 * comes down like any download.
 */
@Component({
  selector: 'app-setup-export',
  styleUrls: ['./import.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, RouterLink],
  template: `
    <header class="su-head mv-head"><h1>{{ t('setup.page.export', 'Export') }}</h1><a class="btn quiet" routerLink="/setup/import"><app-i m="records" [s]="18" />{{ t('setup.page.import', 'Import') }}</a></header>
    <div class="mv">
      <div class="mv-exports">
        <section class="card mv-ex" [attr.aria-label]="t('export.bundle', 'Bundle')">
          <h2><span class="mv-ico"><app-i m="records" [s]="20" /></span>{{ t('export.bundle', 'Bundle') }}</h2>
          <p>{{ t('export.bundle.what', 'Everything in one .zip, to keep or to move: every record of every object with every field, the notes, calls and mail on their timelines, the files, and how Setup is arranged.') }}</p>
          <ul class="mv-carries">
            <li><app-i m="done" [s]="14" [b]="true" />{{ t('export.has.records', 'Records, timelines and files') }}</li>
            <li><app-i m="done" [s]="14" [b]="true" />{{ t('export.has.setup', 'Setup: your own objects and fields, flows, rules, reports and dashboards, list views, templates, hours and response times, who may see what, the audit trail and field history') }}</li>
          </ul>
          <a class="btn primary" href="/api/setup/export" download><app-i m="export" [s]="18" />{{ t('export.bundle.get', 'Download the bundle') }}</a>
          <p class="meta">{{ t('export.bundle.back', 'To load one back, here or into another CRM of this kind, drop it on Import: it is tried, moved and checked like any move.') }} <a routerLink="/setup/import">{{ t('export.bundle.import', 'Go to Import') }}</a></p>
        </section>
        <section class="card mv-ex" [attr.aria-label]="t('export.csv', 'Spreadsheets')">
          <h2><span class="mv-ico csv"><app-i m="doc" [s]="20" /></span>{{ t('export.csv', 'Spreadsheets') }}</h2>
          <p>{{ t('export.csv.what', 'The records only, as a .zip of CSV files, one file per object, for a spreadsheet or another system to open.') }}</p>
          <ul class="mv-carries">
            <li><app-i m="done" [s]="14" [b]="true" />{{ t('export.has.every', 'Every record of every object, with every field') }}</li>
            <li class="not"><app-i m="remove" [s]="14" />{{ t('export.lacks.rest', 'Not the files, the timelines or Setup: the bundle has those') }}</li>
          </ul>
          <a class="btn" href="/api/setup/export?as=csv" download><app-i m="export" [s]="18" />{{ t('export.csv.get', 'Download CSV files') }}</a>
        </section>
      </div>
      <p class="mv-leave"><app-i m="internal" [s]="16" />{{ t('export.never', 'Neither holds a secret. Keys, mailbox connections and the addresses flows call are connected again after a move; people, teams and roles are kept at llocal.') }}</p>
      <p class="mv-leave"><app-i m="promise" [s]="16" />{{ t('export.leave', '{company} can leave whenever it likes, with all of it.', { company: company() }) }}</p>
    </div>
  `,
})
export class SetupExport {
  private readonly api = inject(Api);
  protected readonly t = t;
  protected company() { return this.api.cat()?.company.name || t('export.the_company', 'The company'); }
}
