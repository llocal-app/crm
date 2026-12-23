import { HttpErrorResponse, HttpInterceptorFn, provideHttpClient, withFetch, withInterceptors } from '@angular/common/http';
import { ApplicationConfig, Injectable, effect, inject, provideBrowserGlobalErrorListeners, untracked } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { ActivatedRouteSnapshot, RouterStateSnapshot, Routes, TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { throwError } from 'rxjs';
import { lang } from './i18n';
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
  const first = (path: string) => path.split('/', 3).join('/');
  return first(new URL(req.url, location.origin).pathname) === first(req.url.replace(/[?#].*/, '')) ? next(req) : throwError(() => new HttpErrorResponse({ status: 404, url: req.url }));
};

export function configure(manifest: Manifest, own: Routes): ApplicationConfig {
  defineApp(manifest);
  return {
    providers: [
      provideBrowserGlobalErrorListeners(),
      provideRouter([...own, ...shared], withComponentInputBinding()),
      { provide: TitleStrategy, useClass: ScreenTitle },
      provideHttpClient(withFetch(), withInterceptors([inPlace])),
    ],
  };
}
