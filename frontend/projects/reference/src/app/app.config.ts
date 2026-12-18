import { type ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { kitPagerTexts } from '@idp/shared';

/** The reference page needs no router, HTTP client or API: only the error listeners. */
export const appConfig: ApplicationConfig = {
  providers: [provideBrowserGlobalErrorListeners(), kitPagerTexts],
};
