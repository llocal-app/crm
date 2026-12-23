import { Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, linkedApps, refusal } from '../api';
import { t } from '../i18n';
import { app } from '../manifest';
import { Glyph } from '../marks/marks';
import { SetupApi } from '../setup/api';
import { Toasts } from '../../ui/toasts';

@Component({
  selector: 'app-sample-in',
  imports: [Glyph, RouterLink],
  template: `
    <div class="sample-in" role="status">
      @if (busy()) {
        <span class="sample-n"><app-i m="wait" [s]="16" /><b>{{ going() }}</b></span>
        @if (admin()) {
          <span class="sample-b" role="progressbar" [attr.aria-label]="going()" [attr.aria-valuenow]="share()" aria-valuemin="0" aria-valuemax="100"><i [style.width.%]="share()"></i></span>
          <span class="num">{{ share() }}%</span>
        }
      } @else if (state() === 'failed' || state() === 'stuck') {
        <span class="sample-n"><app-i m="failed" [s]="16" /><b>{{ state() === 'stuck' ? t('sample.stuck', 'Removing the sample data stopped part-way') : t('sample.stopped', 'Adding the sample data stopped part-way') }}</b></span>
        @if (admin()) {<a routerLink="/setup/work">{{ t('sample.why', 'See why') }}</a>}
      } @else {
        <span class="sample-n"><app-i m="records" [s]="16" /><b>{{ t('sample.in', 'Sample data is in') }}</b></span>
        <span class="meta sample-w">{{ t('sample.in.what', 'What you add yourself stays when it goes.') }}</span>
      }
      @if (admin() && !busy() && state() !== 'stuck') {<button type="button" class="btn quiet sm" [disabled]="removing()" (click)="remove()">@if (removing()) {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}{{ removing() ? t('sample.removing', 'Removing…') : t('sample.remove', 'Remove sample data') }}</button>}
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
  protected readonly busy = computed(() => this.state() === 'loading' || this.state() === 'undoing');
  protected readonly going = computed(() => (this.state() === 'undoing' ? t('sample.going', 'Removing the sample data') : t('sample.coming', 'Adding the sample data')));

  constructor() {
    let alive = true;
    // It goes when the sample has gone, whoever did the last of the work.
    inject(DestroyRef).onDestroy(() => {
      alive = false;
      queueMicrotask(() => this.gone());
    });
    // Whichever sample came first, the two are linked once: what someone parts after stays apart.
    effect(() => {
      const done = `${app.id}.sample_linked`, run = String(this.api.cat()?.sample);
      if (this.state() === 'done' && this.admin() && linkedApps().length && localStorage.getItem(done) !== run) untracked(() => this.setup.linkSample().then(x => x.linked && localStorage.setItem(done, run), () => {}));
    });
    effect(() => {
      if (!this.busy() || !this.admin()) return;
      untracked(async () => {
        this.share.set(0);
        while (alive && this.busy()) {
          const worked = (await this.setup.workOnce().catch(() => ({ more: false }))).more;
          const run = (await this.setup.imports().catch(() => [])).find(r => r.id === this.api.cat()?.sample);
          if (run && (run.stuck_job || (run.state !== 'loading' && !run.is_undoing))) return void this.api.catalog.reload();
          if (run) this.share.set(run.share ?? 0);
          if (!worked) await new Promise(done => setTimeout(done, 2500));
        }
      });
    });
  }

  protected async remove() {
    this.removing.set(true);
    try {
      if (await this.setup.removeSample()) this.gone();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      this.removing.set(false);
    }
  }
  private gone() {
    if (!this.removing()) return;
    this.removing.set(false);
    this.toasts.show(t('sample.removed', 'Removed the sample data'));
    this.router.navigate(['/']);
  }
}
