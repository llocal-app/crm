import { HttpErrorResponse, HttpInterceptorFn, provideHttpClient, withInterceptors } from '@angular/common/http';
import { ApplicationConfig, Injectable, effect, inject, provideBrowserGlobalErrorListeners, provideEnvironmentInitializer, untracked } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { ActivatedRouteSnapshot, RouterStateSnapshot, Routes, TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { lang } from './i18n';
import { Look } from './look/look';
import { Manifest, Said, app, defineApp } from './manifest';
import { shared } from './routes';

@Injectable()
class ScreenTitle extends TitleStrategy {
  private readonly title = inject(Title);
  private screen?: Said;

  constructor() {
    super();
    effect(() => { if (lang() && this.screen) untracked(() => this.show()); });
  }

  override updateTitle({ root }: RouterStateSnapshot) {
    this.screen = undefined;
    for (let at: ActivatedRouteSnapshot | null = root; at; at = at.firstChild) this.screen = (at.routeConfig?.title as Said | undefined) ?? this.screen;
    this.show();
  }

  private show() { this.title.setTitle(this.screen ? `${this.screen()} · ${app.name}` : app.name); }
}

// A name from a link or a record stays one part of the address it is put in: with one that climbs out of it, like
// ../../_llocal/logout, nothing is asked.
const inPlace: HttpInterceptorFn = (req, next) => {
  if (!new URL(req.url, location.origin).pathname.startsWith(req.url.split('?')[0].split('/', 3).join('/'))) throw new HttpErrorResponse({ status: 404 });
  return next(req);
};

export function configure(manifest: Manifest, own: Routes): ApplicationConfig {
  defineApp(manifest);
  // Windows has no flags, only two letters for each.
  if (typeof navigator !== 'undefined' && /Windows/.test(navigator.userAgent)) document.documentElement.classList.add('no-flags');
  return {
    providers: [
      provideBrowserGlobalErrorListeners(),
      provideRouter([...own, ...shared], withComponentInputBinding()),
      { provide: TitleStrategy, useClass: ScreenTitle },
      provideHttpClient(withInterceptors([inPlace])),
      provideEnvironmentInitializer(() => { inject(Look); }),
    ],
  };
}
