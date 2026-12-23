import { Component, ViewEncapsulation, inject, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Glyph, Info } from '../marks/marks';
import { t } from '../i18n';
import { SetupApi } from '../setup/api';

@Component({
  selector: 'app-setup-export',
  styleUrls: ['./import.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, RouterLink],
  template: `
    <header class="su-head mv-head"><h1>{{ t('setup.page.export', 'Export') }}</h1><a class="btn quiet" routerLink="/setup/import"><app-i m="records" [s]="18" />{{ t('setup.page.import', 'Import') }}</a></header>
    <div class="mv">
      <div class="mv-exports">
        <section class="card mv-ex" [attr.aria-label]="t('export.bundle', 'Bundle')">
          <h2><span class="mv-ico"><app-i m="records" [s]="20" /></span>{{ t('export.bundle', 'Bundle') }}</h2>
          <p>{{ t('export.bundle.what', 'Everything, to keep or to move.') }}</p>
          <ul class="mv-carries">
            <li><app-i m="done" [s]="14" [b]="true" />{{ t('export.has.records', 'Records, timelines and files') }}</li>
            <li><app-i m="done" [s]="14" [b]="true" />{{ t('export.has.setup', 'Setup, the audit trail and field history') }}</li>
          </ul>
          <a class="btn primary" href="/api/setup/export" download><app-i m="export" [s]="18" />{{ t('export.bundle.get', 'Download the bundle') }}</a>
          @if (kept.value(); as n) {<form class="mv-act" method="post" action="/api/setup/export"><button class="btn">{{ t('export.kept', 'With the {n} kept from you', { n }) }}</button><app-info [text]="t('export.kept.what', 'Notes and records kept to a team or a role you aren’t in. The first download leaves them out. This one has them, each with whom it is kept to, and the audit trail says you took it.')" /></form>}
          <p class="meta">{{ t('export.bundle.back', 'To load one, drop it on Import.') }} <a routerLink="/setup/import">{{ t('export.bundle.import', 'Go to Import') }}</a></p>
        </section>
        <section class="card mv-ex" [attr.aria-label]="t('export.csv', 'Spreadsheets')">
          <h2><span class="mv-ico csv"><app-i m="doc" [s]="20" /></span>{{ t('export.csv', 'Spreadsheets') }}</h2>
          <p>{{ t('export.csv.what', 'The records only, a CSV file an object.') }}</p>
          <ul class="mv-carries">
            <li><app-i m="done" [s]="14" [b]="true" />{{ t('export.has.every', 'Every record, with every field') }}</li>
            <li class="not"><app-i m="remove" [s]="14" />{{ t('export.lacks.rest', 'Not the files, the timelines or Setup') }}</li>
          </ul>
          <a class="btn" href="/api/setup/export?as=csv" download><app-i m="export" [s]="18" />{{ t('export.csv.get', 'Download CSV files') }}</a>
        </section>
      </div>
      <p class="mv-leave"><app-i m="internal" [s]="16" />{{ t('export.never', 'Neither holds a secret: keys and mailboxes are connected again after a move.') }}</p>
    </div>
  `,
})
export class SetupExport {
  private readonly setup = inject(SetupApi);
  protected readonly kept = resource({ loader: () => this.setup.keptFrom() });
  protected readonly t = t;
}
