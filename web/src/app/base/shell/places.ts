import { Injector, Service, computed, inject, runInInjectionContext, signal } from '@angular/core';
import { NavigationEnd, Router } from '@angular/router';
import { Api } from '../api';
import { RailPlace, app } from '../manifest';

const stands = (link: string[]) => link.join('/');

/** Where someone is among the places of the bar, and which of the three screens a phone shows. */
@Service()
export class Places {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly injector = inject(Injector);
  private readonly url = signal(this.router.parseUrl(this.api.browser ? location.pathname + location.search : '/'));
  private readonly at = computed(() => `/${this.url().root.children['primary']?.segments.map(s => s.path).join('/') ?? ''}`);
  /** What stands beside the page, by the name its app gave it in `panes`: the address says ?thread=17. */
  readonly beside = computed(() => {
    const kind = Object.keys(app.rail!.panes ?? {}).find(name => this.url().queryParams[name]);
    return kind ? { kind, of: this.url().queryParams[kind] as string } : undefined;
  }, { equal: (a, b) => a?.kind === b?.kind && a?.of === b?.of });
  readonly all = computed(() => app.rail!.places.filter(p => !p.when || p.when(this.api)));
  readonly here = computed(() => this.all().find(p => [stands(p.link), ...(p.covers ?? [])].some(under => `${this.at()}/`.startsWith(`${under}/`))));
  readonly shows = computed(() => (this.beside() ? 'pane' : this.here()?.list && this.at() === stands(this.here()!.link) ? 'list' : 'page'));

  constructor() { this.router.events.subscribe(e => e instanceof NavigationEnd && this.url.set(this.router.parseUrl(e.urlAfterRedirects))); }

  waits(p: RailPlace) { return runInInjectionContext(this.injector, () => p.count?.() ?? 0); }

  /** What stands beside the page goes; or, on a phone, the page does, and its place's list is there again. */
  back() {
    const beside = this.beside();
    return beside ? this.router.navigate([], { queryParams: { [beside.kind]: null }, queryParamsHandling: 'merge' }) : this.router.navigate(this.here()?.link ?? ['/']);
  }
}
