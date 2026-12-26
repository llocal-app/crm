import { NgComponentOutlet } from '@angular/common';
import { Component, ElementRef, Type, ViewEncapsulation, computed, effect, inject, runInInjectionContext, signal, untracked, viewChild } from '@angular/core';
import { ActivatedRouteSnapshot, RouterLink, RouterOutlet } from '@angular/router';
import { OtherApps } from '../linked/other-apps';
import { t } from '../i18n';
import type { RailMake, RailPlace } from '../manifest';
import { Count, Glyph } from '../marks/marks-shell';
import { Pop } from '../marks/pop';
import { Banner } from './banner';
import { Beneath } from './beneath';
import { Frame } from './frame';
import { Launcher } from './launcher';
import { Mine } from './mine';
import { Places } from './places';
import { SampleIn } from './sample-in';

const least = 200, most = 420;

/**
 * The frame of an app that stays open all day: a bar of places at the far left, the list each brings, the page, and what stands
 * beside it. On a phone the three are a screen each, with the bar at the thumb. An app starts with it in place of App, and says
 * what stands in it in its manifest's `rail`.
 */
@Component({
  selector: 'app-root',
  imports: [Banner, Beneath, Count, Glyph, Launcher, Mine, NgComponentOutlet, OtherApps, Pop, RouterLink, RouterOutlet, SampleIn],
  styleUrl: './rail.css',
  encapsulation: ViewEncapsulation.None,
  host: {
    class: 'shell rail', '[class.searching]': 'searching()', '[class.paned]': '!!places.beside()', '[class.fills]': 'fills()', '[attr.data-shows]': 'places.shows()',
    '[style.--list]': 'width() + "px"', '[attr.inert]': 'api.browser ? null : ""', '(window:beforeunload)': 'leaving.unload($event)',
  },
  template: `
    <a class="skip" href="#main">{{ t('shell.skip', 'Skip to the page') }}</a>
    <nav class="rail-bar" [attr.aria-label]="shell.appName()">
      <button type="button" class="mark" #sw aria-haspopup="menu" [attr.aria-label]="t('shell.app', 'App: {app}', { app: shell.appName() })" (click)="apps.toggle(sw)"><app-i [m]="app.mark" /></button>
      <app-pop #apps role="menu" align="side">
        <a role="menuitem" routerLink="/">{{ shell.appName() }}</a>
        @defer (when apps.open()) {<app-other-apps />}
      </app-pop>
      @for (p of places.all(); track p.link.join('/')) {
        @let n = places.waits(p);
        <a class="rail-p" [class.far]="$index > 2" [class.on]="p === places.here()" [routerLink]="p.link" [attr.aria-current]="p === places.here() ? 'page' : null" [attr.aria-label]="said(p, n)">
          <span><app-i [m]="p.glyph" [s]="24" />@if (n === true) {<i class="rail-dot"></i>} @else if (n) {<app-count [n]="n > 99 ? '99+' : n" tone="new" />}</span>{{ p.label() }}
        </a>
      }
      <button type="button" class="rail-p only-phone" (click)="launch.focus()"><span><app-i m="search" [s]="24" /></span>{{ t('shell.search', 'Search') }}</button>
      <button type="button" class="rail-p" #mo aria-haspopup="menu" [class.on]="url() && !places.here()" (click)="more.toggle(mo)"><span><app-i m="more" [s]="24" /></span>{{ t('shell.more', 'More') }}</button>
      <app-pop #more role="menu" align="side">
        @for (p of places.all().slice(3); track p.link.join('/')) {<a role="menuitem" class="only-phone" [routerLink]="p.link"><app-i [m]="p.glyph" [s]="18" />{{ p.label() }}</a>}
        @if (shell.app() !== 'setup') {
          @for (tab of rest(); track tab.link.join('/')) {<a role="menuitem" [routerLink]="tab.link"><app-i [m]="glyph(tab)" [s]="18" />{{ tab.label }}</a>}
        }
        <a role="menuitem" [routerLink]="shell.bin()"><app-i m="bin" [s]="18" />{{ t('shell.bin', 'Recycle Bin') }}</a>
        @if (api.me()?.is_admin) {<hr /><a role="menuitem" routerLink="/setup"><app-i m="setup" [s]="18" />{{ t('shell.setup', 'Setup') }}</a>}
      </app-pop>
      @if (makes(); as all) {
        <button type="button" class="rail-new" #nb [attr.aria-label]="all.length === 1 ? all[0].label() : t('shell.new', 'New')" [title]="all.length === 1 ? all[0].label() : t('shell.new', 'New')" [attr.aria-haspopup]="all.length === 1 ? null : 'menu'" (click)="all.length === 1 ? make(all[0]) : news.toggle(nb)"><app-i m="new" [s]="24" /></button>
        <app-pop #news role="menu" align="side">@for (m of all; track $index) {<button type="button" role="menuitem" (click)="make(m)"><app-i [m]="m.glyph" [s]="18" />{{ m.label() }}</button>}</app-pop>
      }
      <app-mine align="side" />
    </nav>
    <div class="rail-top"><app-launcher #launch (opened)="searching.set($event)" /></div>
    <div class="rail-said">
      @if (api.cat()?.company?.banner; as says) {@defer (on immediate) {<app-banner [says]="says" [to]="api.cat()!.company.banner_url" />}}
      @if (api.offline()) {<p class="offline" role="status"><app-i m="failed" [s]="16" [b]="true" />{{ t('shell.offline', 'Can’t reach {app}. It will pick up when the connection is back.') }}</p>}
      @if (api.cat()?.sample) {@defer (on immediate) {<app-sample-in />}}
    </div>
    @if (list(); as is) {
      <div class="rail-list">
        <ng-container *ngComponentOutlet="is" />
        <div class="rail-edge" role="separator" tabindex="0" aria-orientation="vertical" [attr.aria-label]="t('rail.width', 'Width of the list')" [attr.aria-valuenow]="width()" [attr.aria-valuemin]="least" [attr.aria-valuemax]="most"
          (pointerdown)="drag($event)" (keydown)="nudge($event)" (dblclick)="widen(usual())"></div>
      </div>
    }
    <main class="rail-page" [class.page]="!fills()" id="main" tabindex="-1" #main><router-outlet /></main>
    @if (places.beside(); as at) {<aside class="rail-pane" [attr.aria-label]="t('rail.beside', 'Beside the page')">@if (pane(); as is) {<ng-container *ngComponentOutlet="is; inputs: { of: at.of }" />}</aside>}
    <app-beneath />
  `,
})
export class Rail extends Frame {
  protected readonly places = inject(Places);
  protected readonly least = least;
  protected readonly most = most;
  private readonly main = viewChild.required<ElementRef<HTMLElement>>('main');
  /** The page is all there is in its sheet, with a head and a foot of its own: its route's data says `fills`. */
  protected readonly fills = computed(() => {
    this.url();
    let at: ActivatedRouteSnapshot = this.router.routerState.snapshot.root;
    while (at.firstChild) at = at.firstChild;
    return !!at.data['fills'];
  });
  protected readonly makes = computed(() => { const all = this.app.rail!.makes?.filter(m => !m.when || m.when(this.api)); return all?.length ? all : undefined; });
  /** The pages of the app that no place leads to. */
  protected readonly rest = computed(() => { const led = this.places.all().map(p => p.link.join('/')); return [...this.shell.tabs(), ...this.shell.more()].filter(t => !t.exact && !led.includes(t.link.join('/'))); });
  protected readonly list = this.loaded(() => (this.shell.app() === 'setup' ? this.setupList : this.places.here()?.list));
  protected readonly pane = this.loaded(() => this.app.rail!.panes?.[this.places.beside()?.kind ?? ''], true);

  protected readonly usual = computed(() => (this.places.here()?.wide ? 380 : 264));
  private readonly keeps = computed(() => `${this.app.id}.list${this.places.here()?.wide ? '.wide' : ''}`);
  private readonly dragged = signal<Record<string, number>>({});
  protected readonly width = computed(() => this.dragged()[this.keeps()] ?? ((this.api.browser && Number(localStorage.getItem(this.keeps()))) || this.usual()));

  private readonly root = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  constructor() {
    super();
    // An iPhone lays its keyboard over a page and pushes it up: the frame is as high as what is seen, and where that is.
    const seen = this.api.browser && matchMedia('(pointer: coarse)').matches ? visualViewport : null;
    const fit = () => { this.root.style.height = `${seen!.height * seen!.scale}px`; this.root.style.top = seen!.scale === 1 ? `${seen!.offsetTop}px` : '0'; };
    seen?.addEventListener('resize', fit);
    seen?.addEventListener('scroll', fit);
  }

  protected override scrolls() { return this.main().nativeElement; }

  /** What a loader gives. Until it has come the one before stays, or, with `anew`, nothing. */
  private loaded(of: () => (() => Promise<Type<unknown>>) | undefined, anew = false) {
    const is = signal<Type<unknown> | undefined>(undefined), wanted = computed(of);
    effect(() => {
      const load = wanted();
      if (anew || !load) is.set(undefined);
      load?.().then(got => load === untracked(wanted) && is.set(got));
    });
    return is.asReadonly();
  }
  private readonly setupList = () => import('./setup-list').then(m => m.SetupList);

  protected make(m: RailMake) { runInInjectionContext(this.injector, m.run); }

  protected said(p: RailPlace, n: number | boolean) {
    return n === true ? t('rail.new', '{place}, something new', { place: p.label() }) : n ? t('rail.waits', '{place}, {n, plural, one {# waiting} other {# waiting}}', { place: p.label(), n }) : p.label();
  }

  protected widen(to: number) { this.dragged.update(all => ({ ...all, [this.keeps()]: Math.max(least, Math.min(most, Math.round(to))) })); localStorage.setItem(this.keeps(), `${this.width()}`); }
  private readonly onward = () => (document.documentElement.dir === 'rtl' ? -1 : 1);
  protected nudge(e: KeyboardEvent) {
    const to = { ArrowLeft: this.width() - 16 * this.onward(), ArrowRight: this.width() + 16 * this.onward(), Home: least, End: most }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    this.widen(to);
  }
  protected drag(e: PointerEvent) {
    const edge = e.currentTarget as HTMLElement, from = e.clientX, was = this.width(), move = (m: PointerEvent) => this.widen(was + (m.clientX - from) * this.onward());
    e.preventDefault();
    edge.setPointerCapture(e.pointerId);
    edge.addEventListener('pointermove', move);
    edge.addEventListener('lostpointercapture', () => edge.removeEventListener('pointermove', move), { once: true });
  }
}
