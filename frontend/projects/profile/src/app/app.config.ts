import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter } from '@angular/router';
import { BUILTIN_BRAND, KIT_PAGER_TEXTS } from '@pico/pico-uikit';
import { IdpBrandMark } from './brand-mark';
import { routes } from './app.routes';
import { unauthorized } from './http';
import { kt } from '@idp/i18n/kit';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideHttpClient(withInterceptors([unauthorized])),
    provideRouter(routes),
    // The app's own logo for the kit's top bar (the kit's placeholder otherwise).
    { provide: BUILTIN_BRAND, useValue: { mark: IdpBrandMark } },
    // The kit has no translations of its own: its words come from the app's catalogue (i18n/en/kit.json).
    {
      provide: KIT_PAGER_TEXTS,
      useValue: () => ({ label: kt('pager.label'), size: kt('pager.size'), prev: kt('pager.prev'), next: kt('pager.next') }),
    },
  ],
};
