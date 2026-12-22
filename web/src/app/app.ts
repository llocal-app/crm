import { Component, ElementRef, afterRenderEffect, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { NavigationEnd, NavigationStart, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { Api, Rec, refusal } from './api';
import { t, useLanguage } from './i18n';
import { Bell } from './crm/bell';
import { Dial, dialers } from './crm/dial';
import { RecordForm } from './crm/form';
import { Launcher } from './crm/launcher';
import { Count, Face, Glyph, Meaning, Tile, drawing } from './crm/marks-shell';
import { Pop } from './crm/pop';
import { Shell, Tab } from './crm/shell';
import { ToastOutlet, Toasts } from './ui/toasts';

/** The app's name: in the browser's tab. */
export const appName = 'llocal CRM';

/** A phone's bar: four places and More. Each app's own four, by what its people open most. */
const docks: Record<string, string[]> = { sales: ['lead', 'opportunity', 'task'], service: ['case', 'article', 'contact'], setup: ['objects', 'flows', 'access'] };
/** A place's glyph where its name is not a meaning of its own (a lead is drawn as "lead"). */
const dockGlyphs: Record<string, Meaning> = { opportunity: 'opp', article: 'knowledge', flows: 'flow', pipelines: 'adjust', forecast: 'forecast', reports: 'report', dashboards: 'dashboard', event: 'calendar', price_book: 'doc', sequences: 'sequence', templates: 'saved', booking: 'booking' };

/**
 * The shell around every screen. A computer: the app switch, "Search or go to", New, the
 * bell, Setup's gear and you; under them the app's tabs, as many as fit, then More. A phone:
 * one row, and four tabs and More along the bottom.
 */
@Component({
  selector: 'app-root',
  imports: [Bell, Count, Face, Glyph, Launcher, Pop, RecordForm, RouterLink, RouterLinkActive, RouterOutlet, Tile, ToastOutlet],
  // Drawn ahead of the app (the prerendered page every path is answered with), the shell takes no press until the app runs it.
  host: { class: 'shell', '[class.searching]': 'searching()', '[attr.inert]': 'api.browser ? null : ""', '(click)': 'pressed($event)' },
  template: `
    <a class="skip" href="#main">{{ t('shell.skip', 'Skip to the page') }}</a>
    <header class="top">
      <div class="top-a">
        <div class="top-l">
          <button type="button" class="appsw" #sw aria-haspopup="menu" [attr.aria-label]="t('shell.app', 'App: {app}', { app: shell.appName() })" (click)="apps.toggle(sw)">
            <span class="mark"><crm-i m="crm" /></span><span class="appsw-n">{{ shell.appName() }}</span><crm-i m="opens" [s]="14" [b]="true" />
          </button>
          <crm-pop #apps role="menu">
            @for (app of shell.apps(); track app) {
              <button type="button" role="menuitem" [class.on]="app === shell.app()" (click)="switch(app)">{{ shell.nameOf(app) }}</button>
            }
            @if (api.me()?.is_admin) {
              <hr />
              <button type="button" role="menuitem" [class.on]="shell.app() === 'setup'" (click)="switch('setup')"><crm-i m="setup" [s]="18" />{{ shell.nameOf('setup') }}</button>
            }
          </crm-pop>
        </div>
        <crm-launcher #launch (opened)="searching.set($event)" />
        <nav class="tools" [attr.aria-label]="t('shell.tools', 'Tools')">
          <button type="button" class="tool only-phone t-search" [attr.aria-label]="t('shell.search', 'Search')" (click)="launch.focus()"><crm-i m="search" /></button>
          @if (creatable().length) {
            <button type="button" class="tool" #nb [attr.aria-label]="t('shell.new', 'New')" [title]="t('shell.new', 'New')" aria-haspopup="menu" (click)="news.toggle(nb)"><crm-i m="new" /></button>
            <crm-pop #news role="menu" align="right">
              @for (o of creatable(); track o.name) {
                <button type="button" role="menuitem" (click)="shell.new(o.name)"><crm-tile [object]="o.name" size="sm" />{{ o.label }}</button>
              }
            </crm-pop>
          }
          @defer (on idle; when belled()) {<crm-bell [tapped]="belled()" />} @placeholder {<button type="button" class="tool bell" (click)="belled.set(true)" [attr.aria-label]="t('bell.label', '{n, plural, =0 {Notifications} other {Notifications, # unread}}', { n: api.unread() })"><crm-i m="bell" />@if (api.unread()) {<crm-count [n]="api.unread() > 99 ? '99+' : api.unread()" tone="new" />}</button>}
          @if (api.me()?.is_admin) {
            <a class="tool hide-phone" [class.on]="shell.app() === 'setup'" routerLink="/setup" [attr.aria-label]="t('shell.setup', 'Setup')" [title]="t('shell.setup', 'Setup')" (click)="shell.open('setup')"><crm-i m="setup" /></a>
          }
          @if (api.me(); as me) {
            <button type="button" class="tool you" #mb [attr.aria-label]="me.name" aria-haspopup="menu" (click)="mine.toggle(mb)"><crm-face [name]="me.name" /></button>
            <crm-pop #mine role="menu" align="right">
              <div class="cmenu-head"><crm-face [name]="me.name" size="lg" /><div><b>{{ me.name }}</b>@if (api.who.hasValue()) {<span class="meta">{{ api.who.value().email }}</span>}</div></div>
              <hr />
              <a role="menuitem" routerLink="/connections" [queryParams]="{ connect: 1 }">{{ t('shell.my_mailbox', 'My mailbox') }}</a>
              <button type="button" role="menuitem" class="hide-phone" (click)="dial.asking.set({ from: mb })">{{ t('dial.with', 'Call with') }} <span class="meta">{{ dial.app()?.name() }}</span></button>
              @if (languages().length > 1) {
                <div class="cmenu-langs" role="group" [attr.aria-label]="t('shell.language', 'Language')">
                  @for (l of languages(); track l) {<button type="button" role="menuitemradio" [attr.aria-checked]="l === lang()" [class.on]="l === lang()" [attr.lang]="l" (click)="speak(l); mine.close()">{{ native(l) }}</button>}
                </div>
                <hr />
              }
              <a role="menuitem" href="/_llocal/logout">{{ t('shell.sign_out', 'Sign out') }}</a>
            </crm-pop>
          }
        </nav>
      </div>
      <nav class="top-b" #bar [attr.aria-label]="shell.appName()">
        @for (tab of shell.tabs(); track tab.link.join('/'); let i = $index) {
          <a class="otab" [class.over]="i >= fit()" [attr.tabindex]="i >= fit() ? -1 : null" [routerLink]="tab.link" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ exact: !!tab.exact }">{{ tab.label }}</a>
        }
        <span class="more-w">
          <button type="button" class="otab om" #mo aria-haspopup="menu" [class.on]="!lit(shell.tabs().slice(0, fit()))" (click)="more.toggle(mo)">{{ t('shell.more', 'More') }}<crm-i m="opens" [s]="14" [b]="true" /></button>
          <crm-pop #more role="menu">
            @for (tab of [...shell.tabs().slice(fit()), ...shell.more()]; track tab.link.join('/')) {
              <a role="menuitem" [routerLink]="tab.link"><crm-i [m]="glyph(tab)" [s]="18" />{{ tab.label }}@if (tab.app) {<span class="meta">{{ t('shell.in_app', 'In {app}', { app: shell.nameOf(tab.app) }) }}</span>}</a>
            }
            @if (shell.tabs().length > fit() || shell.more().length) {<hr />}
            <a role="menuitem" [routerLink]="shell.bin()"><crm-i m="bin" [s]="18" />{{ t('shell.bin', 'Recycle Bin') }}</a>
          </crm-pop>
        </span>
      </nav>
    </header>
    @if (api.offline()) {
      <p class="offline" role="status"><crm-i m="failed" [s]="16" [b]="true" />{{ t('shell.offline', 'Can’t reach the CRM. It will pick up when the connection is back.') }}</p>
    }
    @if (api.cat()?.sample) {
      <!-- The one place that says sample data is in, on every screen while it is, with the one press that takes it out. -->
      <div class="sample-in" role="status">
        <span class="sample-n"><crm-i m="records" [s]="16" /><b>{{ t('sample.in', 'Sample data is in') }}</b></span>
        <span class="meta">{{ t('sample.in.what', 'What you add yourself stays when it goes.') }}</span>
        @if (api.me()?.is_admin) {<button type="button" class="btn quiet sm" [disabled]="removing()" (click)="removeSample()">@if (removing()) {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}{{ removing() ? t('sample.removing', 'Removing…') : t('sample.remove', 'Remove sample data') }}</button>}
      </div>
    }
    <main class="page" id="main" tabindex="-1"><router-outlet /></main>
    <nav class="dock" [attr.aria-label]="shell.appName()">
      @for (tab of dock(); track tab.link.join('/')) {
        <a [routerLink]="tab.link" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ exact: !!tab.exact }"><span class="dock-i"><crm-i [m]="glyph(tab)" [s]="24" /></span>{{ tab.label }}</a>
      }
      <button type="button" #dm aria-haspopup="menu" [class.on]="!lit(dock())" (click)="dmore.toggle(dm)"><span class="dock-i"><crm-i m="more" [s]="24" /></span>{{ t('shell.more', 'More') }}</button>
      <crm-pop #dmore role="menu">
        <!-- One order whatever app is open: the places every app shares, then this app's other tabs, then another app's, which say where they open. -->
        @for (tab of [...shell.more().filter(x => !x.app), ...shell.tabs().filter(x => !dock().includes(x)), ...shell.more().filter(x => x.app)]; track tab.link.join('/')) {
          <a role="menuitem" [routerLink]="tab.link"><crm-i [m]="glyph(tab)" [s]="18" />{{ tab.label }}@if (tab.app) {<span class="meta">{{ t('shell.in_app', 'In {app}', { app: shell.nameOf(tab.app) }) }}</span>}</a>
        }
        <hr />
        <a role="menuitem" [routerLink]="shell.bin()"><crm-i m="bin" [s]="18" />{{ t('shell.bin', 'Recycle Bin') }}</a>
        @if (api.me()?.is_admin && shell.app() !== 'setup') {<a role="menuitem" routerLink="/setup" (click)="shell.open('setup')"><crm-i m="setup" [s]="18" />{{ t('shell.setup', 'Setup') }}</a>}
      </crm-pop>
    </nav>
    <crm-pop #dials role="menu" [label]="t('dial.with', 'Call with')" align="right" (closed)="dial.asking.set(undefined)">
      @for (d of dialers; track d.key) {<button type="button" role="menuitemradio" [attr.aria-checked]="d === dial.app()" [class.on]="d === dial.app()" (click)="dial.pick(d); dials.close()">{{ d.name() }}</button>}
    </crm-pop>
    <ui-toasts />
    @if (shell.adding(); as a) {
      <!-- The form is fetched the first time New is pressed: the first screen loads without it. -->
      @defer (on immediate) {
        <crm-record-form [object]="a.object" [preset]="a.preset ?? {}" [open]="true" (openChange)="shell.adding.set(undefined)" (saved)="made(a, $event)" />
      }
    }
  `,
})
export class App {
  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  protected readonly dial = inject(Dial);
  protected readonly dialers = dialers;
  private readonly dials = viewChild.required<Pop>('dials');
  protected readonly t = t;
  protected readonly lang = this.api.lang;
  /** The bell was tapped before its code had come: it opens as soon as it has. */
  protected readonly belled = signal(false);
  /** Sample data is being taken out. */
  protected readonly removing = signal(false);
  /** The languages the company offers its people; the menu lists them when there is a choice. */
  protected readonly languages = computed(() => this.api.cat()?.company.languages ?? []);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly bar = viewChild.required<ElementRef<HTMLElement>>('bar');
  protected readonly searching = signal(false);
  /** How many tabs fit the row; the rest are under More. */
  protected readonly fit = signal(99);
  private readonly url = signal('');
  /** The page before this one, for going back. */
  private from = '';

  protected readonly creatable = computed(() => this.shell.tabs().flatMap(t => (t.object && this.api.object(t.object)?.may.create ? [this.api.object(t.object)!] : [])));
  protected readonly dock = computed(() => {
    const tabs = this.shell.tabs(), want = docks[this.shell.app()] ?? [];
    const picked = want.flatMap(w => tabs.filter(t => (t.object ?? t.link[1]) === w));
    return [tabs[0], ...(picked.length === 3 ? picked : tabs.slice(1, 4))].map(x => (this.shell.app() !== 'setup' ? x : x === tabs[0] ? { ...x, label: t('shell.setup', 'Setup') } : x.link[1] === 'objects' ? { ...x, label: t('shell.objects', 'Objects') } : x));
  });

  constructor() {
    // A new page opens at its top; going back keeps where the browser left it.
    let back = false;
    this.router.events.subscribe(e => {
      if (e instanceof NavigationStart) back = e.navigationTrigger === 'popstate';
      if (!(e instanceof NavigationEnd)) return;
      if (!back && this.url() && e.urlAfterRedirects.split('?')[0] !== this.url().split('?')[0]) scrollTo(0, 0);
      this.from = this.url();
      this.url.set(e.urlAfterRedirects);
    });
    // Setup's address is Setup's app, however it was reached; leaving it goes back to the person's home app.
    // A record or list of an object the app has no tab for is shown in the app that has one.
    effect(() => {
      const url = this.url(), tabs = this.api.cat()?.tabs ?? [];
      const inSetup = url.startsWith('/setup') && this.api.admin() !== false, object = /^\/o\/([^/?]+)/.exec(url)?.[1];
      untracked(() => {
        const app = this.shell.app();
        if (inSetup && app !== 'setup') this.shell.app.set('setup');
        if (!inSetup && app === 'setup') this.shell.app.set('');
        const home = tabs.find(t => t.object === object)?.app;
        if (object && home && !tabs.some(t => t.app === this.shell.app() && t.object === object)) {
          // Moved into another app by a press, the person is told where they are and can go back.
          const from = this.from;
          this.shell.open(home);
          if (from) this.toasts.show(t('shell.switched_to', 'Switched to {app} to open {plural}', { plural: this.api.object(object)?.plural_label ?? '', app: this.shell.nameOf(home) }), { undo: () => { this.shell.open(app); this.router.navigateByUrl(from); } });
        }
      });
    });
    effect(() => {
      // A person opens in their home app (by their role, Service for support), after that in the one they last used; one they have no tabs in falls to the first they have.
      const apps = this.shell.apps(), home = this.api.me()?.home_app;
      if (apps.length && this.shell.app() !== 'setup' && !apps.includes(this.shell.app())) this.shell.app.set(apps.find(a => a === home) ?? apps[0]);
    });
    effect(() => { const a = this.dial.asking(); if (a) this.dials().show(a.from); });
    afterRenderEffect(onCleanup => {
      this.shell.tabs();
      const bar = this.bar().nativeElement, measure = () => {
        const tabs = [...bar.querySelectorAll<HTMLElement>('a.otab')], room = bar.clientWidth - 24 - bar.querySelector<HTMLElement>('.more-w')!.offsetWidth;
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

  /** A number pressed anywhere is a call. */
  protected pressed(e: MouseEvent) {
    const link = (e.target as Element).closest<HTMLAnchorElement>('a[href^="tel:"]');
    if (link) this.dial.press(e, link);
  }

  /** Whether one of these tabs is the page open: where none is, the page lives under More, which is lit. */
  protected lit(tabs: Tab[]) {
    const at = this.url().split('?')[0];
    return tabs.some(t => (t.exact ? at === t.link.join('/') : at.startsWith(t.link.join('/'))));
  }

  protected glyph(tab: Tab): Meaning {
    const k = tab.object ?? tab.link[1] ?? tab.link[0].slice(1);
    return tab.exact ? (this.shell.app() === 'setup' ? 'setup' : 'home') : (dockGlyphs[k] ?? (k in drawing ? (k as Meaning) : 'custom'));
  }

  protected switch(app: string) {
    this.shell.open(app);
    this.router.navigate([app === 'setup' ? '/setup' : '/']);
  }

  protected made(a: { object: string; stay?: boolean }, rec: Rec) {
    if (!a.stay) return void this.router.navigate(['/o', a.object, rec['id']]);
    const o = this.api.object(a.object)!;
    this.toasts.show(t('shell.saved', 'Saved the {object, lower} “{name}”', { object: o.label, name: rec[o.name_field ?? 'name'] ?? '' }));
  }

  /** Takes the sample data out, and goes Home, where the way in is again. */
  protected async removeSample() {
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

  /** A language by its own name: "polski", "English". */
  protected native(l: string) {
    const name = new Intl.DisplayNames([l], { type: 'language' }).of(l) ?? l;
    return name.charAt(0).toLocaleUpperCase(l) + name.slice(1);
  }

  /** The person's own choice, kept for them; the screen they are on stays. */
  protected async speak(l: string) {
    await this.api.setLanguage(l);
    await useLanguage(l);
  }
}
