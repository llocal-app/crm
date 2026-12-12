import { Component, inject, signal } from '@angular/core';
import { Api } from './api';
import { fullDay } from './crm/format';
import { Glyph } from './crm/marks';
import { About, SetupApi } from './setup-api';

/** About: what this CRM is, the version that is running and the kit it stands on, its licence, and where the company's data lives. */
@Component({
  selector: 'app-setup-about',
  imports: [Glyph],
  template: `
    <header class="su-head"><h1>About</h1></header>
    <section class="card about">
      <span class="mark lgm"><crm-i m="crm" [s]="24" /></span>
      <div><h2>llocal CRM</h2><p class="meta">Open source, MIT licensed</p></div>
      <dl class="about-l">
        <div><dt>Version</dt><dd>@if (about(); as a) {<b>{{ a.version }}</b>@if (a.built_at) {<span class="meta"> · built {{ fullDay(a.built_at) }}</span>}@if (a.revision) {<span class="meta mono" title="The commit it was built from"> · {{ a.revision.slice(0, 7) }}</span>}} @else {<span class="skel" style="width:120px"></span>}</dd></div>
        <div><dt>Built on</dt><dd><a href="https://github.com/llocal-app/kit" target="_blank" rel="noopener">llocal’s kit@if (about()?.kit; as k) { {{ k }}}<crm-i m="out" [s]="12" [b]="true" /></a></dd></div>
        <div><dt>Company</dt><dd>{{ api.cat()?.company?.name || 'No name yet' }}</dd></div>
        <div><dt>Data</dt><dd>Stored at llocal, in this app’s own file</dd></div>
      </dl>
    </section>
  `,
})
export class SetupAbout {
  protected readonly api = inject(Api);
  protected readonly fullDay = fullDay;
  protected readonly about = signal<About | undefined>(undefined);

  constructor() {
    if (this.api.browser) inject(SetupApi).about().then(a => this.about.set(a), () => this.about.set({}));
  }
}
