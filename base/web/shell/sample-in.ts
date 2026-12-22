import { Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { t } from '../i18n';
import { Glyph } from '../marks/marks-shell';
import { SetupApi } from '../setup/api';
import { Toasts } from '../../ui/toasts';

@Component({
  selector: 'app-sample-in',
  imports: [Glyph, RouterLink],
  template: `
    <div class="sample-in" role="status">
      @if (state() === 'loading') {
        <span class="sample-n"><app-i m="wait" [s]="16" /><b>{{ t('sample.coming', 'Adding the sample data') }}</b></span>
        @if (admin()) {
          <span class="sample-b" role="progressbar" [attr.aria-label]="t('sample.coming', 'Adding the sample data')" [attr.aria-valuenow]="share()" aria-valuemin="0" aria-valuemax="100"><i [style.width.%]="share()"></i></span>
          <span class="num">{{ share() }}%</span>
        }
      } @else if (state() === 'failed') {
        <span class="sample-n"><app-i m="failed" [s]="16" /><b>{{ t('sample.stopped', 'Adding the sample data stopped part-way') }}</b></span>
        @if (admin()) {<a routerLink="/setup/work">{{ t('sample.why', 'See why') }}</a>}
      } @else {
        <span class="sample-n"><app-i m="records" [s]="16" /><b>{{ t('sample.in', 'Sample data is in') }}</b></span>
        <span class="meta sample-w">{{ t('sample.in.what', 'What you add yourself stays when it goes.') }}</span>
      }
      @if (admin() && state() !== 'loading') {<button type="button" class="btn quiet sm" [disabled]="removing()" (click)="remove()">@if (removing()) {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}{{ removing() ? t('sample.removing', 'Removing…') : t('sample.remove', 'Remove sample data') }}</button>}
    </div>
  `,
  styles: `
    .sample-in{display:flex;flex-wrap:wrap;align-items:center;justify-content:center;gap:4px 12px;padding:6px var(--gutter);background:var(--accent-wash);color:var(--accent-ink);text-align:center}
    .sample-n{display:inline-flex;align-items:center;gap:6px;font-weight:var(--weight-strong)}
    .sample-b{flex:0 1 12rem;height:6px;border-radius:3px;background:var(--wash-strong);overflow:hidden}
    .sample-b i{display:block;height:100%;border-radius:3px;background:var(--accent-ink);transition:width var(--base) var(--ease)}
    a{color:inherit;text-decoration:underline}
    .btn .dots{margin-inline-end:4px}
    .num{min-width:4ch;text-align:end}
    @media (max-width:639.98px){.sample-in{justify-content:space-between;text-align:start}.sample-b{flex:1 1 4rem}.sample-w{order:3;flex-basis:100%}}
  `,
})
export class SampleIn {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly removing = signal(false);
  protected readonly share = signal(0);
  protected readonly admin = computed(() => this.api.me()?.is_admin);
  protected readonly state = computed(() => this.api.cat()?.sample_state);

  constructor() {
    let alive = true;
    inject(DestroyRef).onDestroy(() => (alive = false));
    effect(() => {
      if (this.state() !== 'loading' || !this.admin()) return;
      untracked(async () => {
        while (alive && this.state() === 'loading') {
          const worked = (await this.setup.workOnce().catch(() => ({ more: false }))).more;
          const run = (await this.setup.imports().catch(() => [])).find(r => r.id === this.api.cat()?.sample);
          if (run && run.state !== 'loading') return void this.api.catalog.reload();
          if (run) this.share.set(run.share ?? 0);
          if (!worked) await new Promise(done => setTimeout(done, 2500));
        }
      });
    });
  }

  protected async remove() {
    this.removing.set(true);
    try {
      await this.api.removeSample();
      this.toasts.show(t('sample.removed', 'Removed the sample data'));
      this.router.navigate(['/']);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    this.removing.set(false);
  }
}
