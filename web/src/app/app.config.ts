import { provideHttpClient, withFetch } from '@angular/common/http';
import { ApplicationConfig, Injectable, inject, provideBrowserGlobalErrorListeners } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { RouterStateSnapshot, TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { appName } from './base/shell/app';
import { routes } from './app.routes';

/** The browser's tab: the screen's title, then the app's name ("Items · Team list"). */
@Injectable()
class ScreenTitle extends TitleStrategy {
  private readonly title = inject(Title);

  override updateTitle(snapshot: RouterStateSnapshot) {
    const screen = this.buildTitle(snapshot);
    this.title.setTitle(screen ? `${screen} · ${appName}` : appName);
  }
}

// No provideClientHydration: llocal's kit answers every path with the index.html "/"
// prerendered, so the page renders afresh in the browser instead of hydrating it.
export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(routes, withComponentInputBinding()),
    { provide: TitleStrategy, useClass: ScreenTitle },
    provideHttpClient(withFetch()),
  ],
};
