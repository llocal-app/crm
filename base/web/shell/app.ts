import { NgComponentOutlet } from '@angular/common';
import { Component, ElementRef, Injector, Type, afterRenderEffect, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { NavigationEnd, NavigationStart, Router, RouterLink, RouterOutlet } from '@angular/router';
import { Api, Rec } from '../api';
import { t, useLanguage } from '../i18n';
import { Leaving } from '../leaving';
import { app } from '../manifest';
import { Banner } from './banner';
import { Bell } from './bell';
import { CallWith, Dialers } from './dial';
import { RecordForm } from '../form/form';
import { Launcher } from './launcher';
import { OtherApps } from '../linked/other-apps';
import { Leave } from './leave';
import { SampleIn } from './sample-in';
import { Count, Face, Glyph, Meaning, Tile, drawing, glyphFor } from '../marks/marks-shell';
import { Pop } from '../marks/pop';
import { Shell, Tab } from './shell';
import type { Toasts } from '../../ui/toasts';
import { ToastOutlet } from '../../ui/toasts';

// Back goes to where the page was left, once what is on it has come again: until then it is too short.
function returnTo(y: number) {
  const seen = new ResizeObserver(() => { scrollTo(0, y); if (scrollY > y - 2) stop(); }), stop = () => { seen.disconnect(); clearTimeout(soon); removeEventListener('pointerdown', stop); removeEventListener('wheel', stop); }, soon = setTimeout(stop, 5000);
  addEventListener('pointerdown', stop);
  addEventListener('wheel', stop);
  if (y) seen.observe(document.body); else stop();
}

@Component({
  selector: 'app-root',
  imports: [Banner, Bell, CallWith, Count, Dialers, Face, Glyph, Launcher, Leave, NgComponentOutlet, OtherApps, Pop, RecordForm, RouterLink, RouterOutlet, SampleIn, Tile, ToastOutlet],
  host: { class: 'shell', '[class.searching]': 'searching()', '[attr.inert]': 'api.browser ? null : ""', '(click)': 'press($event)', '(window:beforeunload)': 'leaving.unload($event)' },
  template: `
    <a class="skip" href="#main">{{ t('shell.skip', 'Skip to the page') }}</a>
    @if (api.cat()?.company?.banner; as says) {@defer (on immediate) {<app-banner [says]="says" [to]="api.cat()!.company.banner_url" />}}
    <header class="top">
      <div class="top-a">
        <div class="top-l">
          <button type="button" class="appsw" #sw aria-haspopup="menu" [attr.aria-label]="t('shell.app', 'App: {app}', { app: shell.appName() })" (click)="apps.toggle(sw)">
            <span class="mark"><app-i [m]="app.mark" /></span>@if (!app.wordless) {<span class="appsw-n">{{ shell.appName() }}</span>}<app-i m="opens" [s]="14" [b]="true" />
          </button>
          <app-pop #apps role="menu">
            @for (a of shell.apps(); track a) {
              <button type="button" role="menuitem" [class.on]="a === shell.app()" (click)="switch(a)">{{ shell.nameOf(a) }}</button>
            }
            @if (api.me()?.is_admin) {
              <hr />
              <button type="button" role="menuitem" [class.on]="shell.app() === 'setup'" (click)="switch('setup')"><app-i m="setup" [s]="18" />{{ shell.nameOf('setup') }}</button>
            }
            @defer (when apps.open()) {<app-other-apps />}
          </app-pop>
        </div>
        <app-launcher #launch (opened)="searching.set($event)" />
        <nav class="tools" [attr.aria-label]="t('shell.tools', 'Tools')">
          <button type="button" class="tool only-phone t-search" [attr.aria-label]="t('shell.search', 'Search')" (click)="launch.focus()"><app-i m="search" /></button>
          @if (app.makes; as one) {
            @if (api.object(one.object)?.may?.create) {<button type="button" class="tool" [attr.aria-label]="one.label()" [title]="one.label()" (click)="one.run()"><app-i m="new" /></button>}
          } @else if (creatable().length) {
            <button type="button" class="tool" #nb [attr.aria-label]="t('shell.new', 'New')" [title]="t('shell.new', 'New')" aria-haspopup="menu" (click)="news.toggle(nb)"><app-i m="new" /></button>
            <app-pop #news role="menu" align="right">
              @for (o of creatable(); track o.name) {
                <button type="button" role="menuitem" (click)="shell.new(o.name)"><app-tile [object]="o.name" size="sm" />{{ o.label }}</button>
              }
            </app-pop>
          }
          @defer (on idle; when belled()) {<app-bell [tapped]="belled()" />} @placeholder {<button type="button" class="tool bell" (click)="belled.set(true)" [attr.aria-label]="t('bell.label', '{n, plural, =0 {Notifications} other {Notifications, # unread}}', { n: api.unread() })"><app-i m="bell" />@if (api.unread()) {<app-count [n]="api.unread() > 99 ? '99+' : api.unread()" tone="new" />}</button>}
          @if (api.me()?.is_admin) {
            <a class="tool hide-phone" [class.on]="shell.app() === 'setup'" routerLink="/setup" [attr.aria-label]="t('shell.setup', 'Setup')" [title]="t('shell.setup', 'Setup')" (click)="shell.open('setup')"><app-i m="setup" /></a>
          }
          @if (api.me(); as me) {
            <button type="button" class="tool you" #mb [attr.aria-label]="me.name" aria-haspopup="menu" (click)="mine.toggle(mb)"><app-face [name]="me.name" /></button>
            <app-pop #mine role="menu" align="right">
              <div class="cmenu-head"><app-face [name]="me.name" size="lg" /><div><b>{{ me.name }}</b>@if (api.who.hasValue()) {<span class="meta">{{ api.who.value().email }}</span>}</div></div>
              <hr />
              @for (m of app.mine; track m.link) {<a role="menuitem" [routerLink]="m.link" [queryParams]="m.query">{{ m.label() }}</a>}
              @if (phones()) {@defer (on idle) {<app-call-with [from]="mb" />}}
              @if (languages().length > 1) {
                <div class="cmenu-langs" role="group" [attr.aria-label]="t('shell.language', 'Language')">
                  @for (l of languages(); track l) {<button type="button" role="menuitemradio" [attr.aria-checked]="l === lang()" [class.on]="l === lang()" [attr.lang]="l" (click)="speak(l); mine.close()">{{ native(l) }}</button>}
                </div>
                <hr />
              }
              <a role="menuitem" href="/_llocal/logout">{{ t('shell.sign_out', 'Sign out') }}</a>
            </app-pop>
          }
        </nav>
      </div>
      <nav class="top-b" #bar [attr.aria-label]="shell.appName()">
        @if (shell.app() === 'setup') {<a class="otab out" [routerLink]="back()"><app-i m="back" [s]="14" [b]="true" />{{ t('shell.back_to', 'Back to {app}', { app: shell.nameOf(shell.was()) }) }}</a>}
        @for (tab of shell.tabs(); track tab.link.join('/'); let i = $index) {
          <a class="otab" [class.over]="i >= fit()" [attr.tabindex]="i >= fit() ? -1 : null" [routerLink]="tab.link" [class.on]="lit([tab])" [attr.aria-current]="lit([tab]) ? 'page' : null">{{ tab.label }}</a>
        }
        <span class="more-w">
          <button type="button" class="otab om" #mo aria-haspopup="menu" [class.on]="!lit(shell.tabs().slice(0, fit()))" (click)="more.toggle(mo)">{{ t('shell.more', 'More') }}<app-i m="opens" [s]="14" [b]="true" /></button>
          <app-pop #more role="menu">
            @for (tab of [...shell.tabs().slice(fit()), ...shell.more()]; track tab.link.join('/')) {
              <a role="menuitem" [routerLink]="tab.link"><app-i [m]="glyph(tab)" [s]="18" />{{ tab.label }}@if (tab.app) {<span class="meta">{{ t('shell.in_app', 'In {app}', { app: shell.nameOf(tab.app) }) }}</span>}</a>
            }
            @if (shell.tabs().length > fit() || shell.more().length) {<hr />}
            <a role="menuitem" [routerLink]="shell.bin()"><app-i m="bin" [s]="18" />{{ t('shell.bin', 'Recycle Bin') }}</a>
          </app-pop>
        </span>
      </nav>
    </header>
    @if (api.offline()) {
      <p class="offline" role="status"><app-i m="failed" [s]="16" [b]="true" />{{ t('shell.offline', 'Can’t reach {app}. It will pick up when the connection is back.') }}</p>
    }
    @if (api.cat()?.sample) {@defer (on immediate) {<app-sample-in />}}
    <main class="page" id="main" tabindex="-1"><router-outlet /></main>
    <nav class="dock" [attr.aria-label]="shell.appName()">
      @for (tab of dock(); track tab.link.join('/')) {
        <a [routerLink]="tab.link" [class.on]="lit([tab])" [attr.aria-current]="lit([tab]) ? 'page' : null"><span class="dock-i"><app-i [m]="glyph(tab)" [s]="24" /></span>{{ tab.label }}</a>
      }
      <button type="button" #dm aria-haspopup="menu" [class.on]="!lit(dock())" (click)="dmore.toggle(dm)"><span class="dock-i"><app-i m="more" [s]="24" /></span>{{ t('shell.more', 'More') }}</button>
      <app-pop #dmore role="menu">
        @for (tab of [...shell.more().filter(x => !x.app), ...shell.tabs().filter(x => !dock().includes(x)), ...shell.more().filter(x => x.app)]; track tab.link.join('/')) {
          <a role="menuitem" [routerLink]="tab.link"><app-i [m]="glyph(tab)" [s]="18" />{{ tab.label }}@if (tab.app) {<span class="meta">{{ t('shell.in_app', 'In {app}', { app: shell.nameOf(tab.app) }) }}</span>}</a>
        }
        <hr />
        <a role="menuitem" [routerLink]="shell.bin()"><app-i m="bin" [s]="18" />{{ t('shell.bin', 'Recycle Bin') }}</a>
        @if (shell.app() === 'setup') {<a role="menuitem" [routerLink]="back()"><app-i m="back" [s]="18" />{{ t('shell.back_to', 'Back to {app}', { app: shell.nameOf(shell.was()) }) }}</a>}
        @else if (api.me()?.is_admin) {<a role="menuitem" routerLink="/setup" (click)="shell.open('setup')"><app-i m="setup" [s]="18" />{{ t('shell.setup', 'Setup') }}</a>}
      </app-pop>
    </nav>
    @if (phones()) {@defer (on idle; when pressed()) {<app-dialers [pressed]="pressed()" />}}
    @defer (on idle) {<ui-toasts />}
    @if (leaving.asking(); as answer) {@defer (on immediate) {<app-leave [answer]="answer" />}}
    <ng-container [ngComponentOutlet]="beside() ?? null" />
    @if (shell.adding(); as a) {
      @defer (on immediate) {
        <app-record-form [object]="a.object" [preset]="a.preset ?? {}" [open]="true" (openChange)="shell.adding.set(undefined)" (saved)="made(a, $event)" />
      }
    }
  `,
})
export class App {
  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  protected readonly leaving = inject(Leaving);
  protected readonly t = t;
  protected readonly app = app;
  protected readonly lang = this.api.lang;
  protected readonly belled = signal(false);
  protected readonly pressed = signal<{ link: HTMLElement } | undefined>(undefined);
  protected readonly languages = computed(() => this.api.cat()?.company.languages ?? []);
  protected readonly phones = computed(() => !!this.api.cat()?.objects.some(o => o.fields.some(f => f.type === 'phone')));
  private readonly router = inject(Router);
  private readonly injector = inject(Injector);
  private readonly bar = viewChild.required<ElementRef<HTMLElement>>('bar');
  protected readonly searching = signal(false);
  protected readonly fit = signal(99);
  private readonly url = signal('');
  private from = '';
  protected readonly beside = signal<Type<unknown> | undefined>(undefined);
  protected readonly back = computed(() => this.router.parseUrl(this.shell.before()));

  protected readonly creatable = computed(() => this.shell.tabs().flatMap(t => (t.object && this.api.object(t.object)?.may.create ? [this.api.object(t.object)!] : [])));
  protected readonly dock = computed(() => {
    const tabs = this.shell.tabs(), want = this.shell.app() === 'setup' ? ['objects', 'flows', 'access'] : (app.apps[this.shell.app()]?.dock ?? []);
    const picked = want.flatMap(w => tabs.filter(t => (t.object ?? t.link[1]) === w));
    return [tabs[0], ...(picked.length === 3 ? picked : tabs.slice(1, 4))].map(x => (this.shell.app() !== 'setup' ? x : x === tabs[0] ? { ...x, label: t('shell.setup', 'Setup') } : x.link[1] === 'objects' ? { ...x, label: t('shell.objects', 'Objects') } : x));
  });

  constructor() {
    if (this.api.browser) app.beside?.().then(c => this.beside.set(c));
    let back = false;
    const left = new Map<string, number>();
    this.router.events.subscribe(e => {
      if (e instanceof NavigationStart) { back = e.navigationTrigger === 'popstate'; if (this.url()) left.set(this.url(), scrollY); }
      if (!(e instanceof NavigationEnd)) return;
      if (back) returnTo(left.get(e.urlAfterRedirects) ?? 0);
      else if (this.url() && e.urlAfterRedirects.split('?')[0] !== this.url().split('?')[0]) scrollTo(0, 0);
      this.from = this.url();
      this.url.set(e.urlAfterRedirects);
      if (!e.urlAfterRedirects.startsWith('/setup')) this.shell.before.set(e.urlAfterRedirects);
    });
    effect(() => {
      const url = this.url(), tabs = this.api.cat()?.tabs ?? [];
      const inSetup = url.startsWith('/setup') && this.api.admin() !== false, object = /^\/o\/([^/?]+)/.exec(url)?.[1];
      untracked(() => {
        const app = this.shell.app();
        if (inSetup && app !== 'setup') this.shell.app.set('setup');
        if (!inSetup && app === 'setup') this.shell.app.set(this.shell.was());
        const own = tabs.filter(t => t.object === object), home = (own.find(t => t.app === this.api.me()?.home_app) ?? own[0])?.app;
        if (object && home && !tabs.some(t => t.app === this.shell.app() && t.object === object)) {
          const from = this.from;
          this.shell.open(home);
          if (from) this.toast(t('shell.switched_to', 'Switched to {app} to open {plural}', { plural: this.api.object(object)?.plural_label ?? '', app: this.shell.nameOf(home) }), { undo: () => { this.shell.open(app); this.router.navigateByUrl(from); } });
        }
      });
    });
    effect(() => {
      const apps = this.shell.apps(), home = this.api.me()?.home_app;
      if (apps.length && this.shell.app() !== 'setup' && !apps.includes(this.shell.app())) this.shell.app.set(apps.find(a => a === home) ?? apps[0]);
    });
    afterRenderEffect(onCleanup => {
      this.shell.tabs();
      const bar = this.bar().nativeElement, measure = () => {
        const tabs = [...bar.querySelectorAll<HTMLElement>('a.otab:not(.out)')], room = bar.clientWidth - 24 - [...bar.querySelectorAll<HTMLElement>('.more-w,.out')].reduce((all, one) => all + one.offsetWidth + 2, 0);
        let used = 0, fit = 0;
        for (const t of tabs) {
          used += t.offsetWidth + 2;
          if (used > room) break;
          fit++;
        }
        this.fit.set(fit);
      };
      const watch = new ResizeObserver(measure);
      watch.observe(bar);
      document.fonts.ready.then(measure);
      onCleanup(() => watch.disconnect());
    });
  }

  // A number pressed before the dialers have loaded is kept for them.
  protected press(e: MouseEvent) {
    const link = (e.target as Element).closest<HTMLElement>('a[href^="tel:"]');
    if (!link) return;
    if (!matchMedia('(pointer: coarse)').matches) e.preventDefault();
    this.pressed.set({ link });
  }
  protected lit(tabs: Tab[]) {
    const at = this.url().split('?')[0];
    return tabs.some(t => (t.exact ? at === t.link.join('/') : [t.link.join('/'), ...(t.covers ?? [])].some(under => `${at}/`.startsWith(`${under}/`))));
  }

  protected glyph(tab: Tab): Meaning {
    const named = tab.link[1] ?? '';
    return tab.glyph ?? (tab.exact ? (this.shell.app() === 'setup' ? 'setup' : 'home') : (tab.object ? glyphFor(tab.object) : drawing(named) ? (named as Meaning) : 'custom'));
  }

  protected switch(app: string) {
    this.shell.open(app);
    this.router.navigate([app === 'setup' ? '/setup' : '/']);
  }

  protected made(a: { object: string; stay?: boolean }, rec: Rec) {
    if (!a.stay) return void this.router.navigate(['/o', a.object, rec['id']]);
    const o = this.api.object(a.object)!;
    this.toast(t('shell.saved', 'Saved the {object, lower} “{name}”', { object: o.label, name: rec[o.name_field ?? 'name'] ?? '' }));
  }

  private async toast(...said: Parameters<Toasts['show']>) {
    this.injector.get((await import('../../ui/toasts')).Toasts).show(...said);
  }

  protected native(l: string) {
    const name = new Intl.DisplayNames([l], { type: 'language' }).of(l) ?? l;
    return name.charAt(0).toLocaleUpperCase(l) + name.slice(1);
  }

  protected async speak(l: string) {
    await this.api.setLanguage(l);
    await useLanguage(l);
  }
}
