import { Component, inject, signal } from '@angular/core';
import { Api } from '../api';
import { fullDay } from '../format';
import { app } from '../manifest';
import { Glyph } from '../marks/marks';
import { About, SetupApi } from './api';
import { t } from '../i18n';

@Component({
  selector: 'app-setup-about',
  imports: [Glyph],
  template: `
    <header class="su-head"><h1>{{ t('setup.page.about', 'About') }}</h1></header>
    <section class="card about">
      <span class="mark lgm"><app-i [m]="app.mark" [s]="24" /></span>
      <div><h2>{{ app.name }}</h2><p class="meta">{{ t('about.open', 'Open source, MIT licensed') }}</p></div>
      <dl class="about-l">
        <div><dt>{{ t('about.version', 'Version') }}</dt><dd>@if (about(); as a) {<b>{{ a.version }}</b>@if (a.built_at) {<span class="meta"> · {{ t('about.built', 'built {when}', { when: fullDay(a.built_at) }) }}</span>}@if (a.revision) {<span class="meta mono" [title]="t('about.commit', 'The commit it was built from')"> · {{ a.revision.slice(0, 7) }}</span>}} @else {<span class="skel" style="width:120px"></span>}</dd></div>
        <div><dt>{{ t('about.built_on', 'Built on') }}</dt><dd><a href="https://github.com/llocal-app/kit" target="_blank" rel="noopener">{{ t('about.kit', 'llocal’s kit') }}@if (about()?.kit; as k) { {{ k }}}<app-i m="out" [s]="12" [b]="true" /></a></dd></div>
        <div><dt>{{ t('setup.page.company', 'Company') }}</dt><dd>{{ api.cat()?.company?.name || t('company.no_name', 'No name yet') }}</dd></div>
        <div><dt>{{ t('about.data', 'Data') }}</dt><dd>{{ t('about.stored', 'Stored at llocal, in this app’s own file') }}</dd></div>
        <div><dt>{{ t('about.licenses', 'Licenses') }}</dt><dd><a href="/3rdpartylicenses.txt" target="_blank">{{ t('about.licenses_of', 'What it is built with') }}</a><span class="meta"> · </span><a href="/OFL.txt" target="_blank">{{ t('about.typeface', 'Figtree, its typeface') }}</a></dd></div>
      </dl>
    </section>
  `,
})
export class SetupAbout {
  protected readonly t = t;
  protected readonly api = inject(Api);
  protected readonly app = app;
  protected readonly fullDay = fullDay;
  protected readonly about = signal<About | undefined>(undefined);

  constructor() {
    if (this.api.browser) inject(SetupApi).about().then(a => this.about.set(a), () => this.about.set({}));
  }
}
