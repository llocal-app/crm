import { provideHttpClient, withFetch } from '@angular/common/http';
import { ApplicationConfig, Injectable, effect, inject, provideBrowserGlobalErrorListeners, untracked } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { ActivatedRouteSnapshot, RouterStateSnapshot, Routes, TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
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

export function configure(manifest: Manifest, own: Routes): ApplicationConfig {
  defineApp(manifest);
  return {
    providers: [
      provideBrowserGlobalErrorListeners(),
      provideRouter([...own, ...shared], withComponentInputBinding()),
      { provide: TitleStrategy, useClass: ScreenTitle },
      provideHttpClient(withFetch()),
    ],
  };
}
