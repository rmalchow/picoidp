import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { type ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { routes } from './app.routes';
import { IDP_BUILTIN_BRAND, THEME_KEY, kitPagerTexts } from '@idp/shared';
import { adminUnauthorized } from './reentry';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(routes, withComponentInputBinding()),
    provideHttpClient(withInterceptors([adminUnauthorized])),
    IDP_BUILTIN_BRAND,
    kitPagerTexts,
    { provide: THEME_KEY, useValue: 'idp.theme' }, // the key scheme.js reads: the pick carries over from the sign-in pages
  ],
};
