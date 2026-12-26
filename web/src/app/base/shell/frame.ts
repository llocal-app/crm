import { Directive, Injector, computed, effect, inject, signal, untracked } from '@angular/core';
import { NavigationEnd, NavigationStart, Router } from '@angular/router';
import { Api } from '../api';
import { t } from '../i18n';
import { Leaving } from '../leaving';
import { app } from '../manifest';
import { Meaning, drawing, glyphFor } from '../marks/marks-shell';
import type { Toasts } from '../../ui/toasts';
import { Shell, Tab } from './shell';

const bare = (url: string) => url.split('?')[0];

// Back goes to where the page was left, once what is on it has come again: until then it is too short.
function returnTo(at: Element, y: number) {
  const seen = new ResizeObserver(() => { at.scrollTo(0, y); if (at.scrollTop > y - 2) stop(); }), stop = () => { seen.disconnect(); clearTimeout(soon); removeEventListener('pointerdown', stop); removeEventListener('wheel', stop); }, soon = setTimeout(stop, 5000);
  addEventListener('pointerdown', stop);
  addEventListener('wheel', stop);
  if (y) seen.observe(at.lastElementChild!); else stop();
}

export const toasted = async (injector: Injector, ...said: Parameters<Toasts['show']>) => injector.get((await import('../../ui/toasts')).Toasts).show(...said);

/** What stands round an app's pages, whichever way it is laid out: it knows where someone is, and finds a page again where it was left. */
@Directive()
export abstract class Frame {
  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  protected readonly leaving = inject(Leaving);
  protected readonly router = inject(Router);
  protected readonly injector = inject(Injector);
  protected readonly t = t;
  protected readonly app = app;
  protected readonly searching = signal(false);
  protected readonly url = signal('');
  private from = '';
  protected readonly back = computed(() => this.router.parseUrl(this.shell.before()));

  /** What scrolls as a page is read. */
  protected scrolls(): Element { return document.scrollingElement!; }

  constructor() {
    let back = false;
    const left = new Map<string, number>();
    this.router.events.subscribe(e => {
      if (e instanceof NavigationStart) { back = e.navigationTrigger === 'popstate'; if (this.url()) left.set(this.url(), this.scrolls().scrollTop); }
      if (!(e instanceof NavigationEnd)) return;
      if (back) returnTo(this.scrolls(), left.get(e.urlAfterRedirects) ?? 0);
      else if (this.url() && bare(e.urlAfterRedirects) !== bare(this.url())) this.scrolls().scrollTo(0, 0);
      this.from = this.url();
      this.url.set(e.urlAfterRedirects);
      if (!e.urlAfterRedirects.startsWith('/setup')) this.shell.leaves(e.urlAfterRedirects);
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
          if (from) toasted(this.injector, t('shell.switched_to', 'Switched to {app} to open {plural}', { plural: this.api.object(object)?.plural_label ?? '', app: this.shell.nameOf(home) }), { undo: () => { this.shell.open(app); this.router.navigateByUrl(from); } });
        }
      });
    });
    effect(() => {
      const apps = this.shell.apps(), home = this.api.me()?.home_app;
      if (apps.length && this.shell.app() !== 'setup' && !apps.includes(this.shell.app())) this.shell.app.set(apps.find(a => a === home) ?? apps[0]);
    });
  }

  protected lit(tabs: Tab[]) {
    const at = bare(this.url());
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
}
