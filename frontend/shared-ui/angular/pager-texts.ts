import { InjectionToken } from '@angular/core';

/** The words a pager shows. Every app supplies them (see the usage document, `shared-ui/USAGE.md`). */
export interface PagerTexts {
  /** The pager's name for screen readers, e.g. "Pages". */
  label: string;
  /** The page-size select, e.g. "Page size". */
  size: string;
  /** The previous-page button, e.g. "Previous page". */
  prev: string;
  /** The next-page button, e.g. "Next page". */
  next: string;
}

/**
 * The pager's words, provided once for the whole app. A function, so that a language change is read on the next render
 * without the app providing it again. A pager rendered without this provider throws an error that names it.
 *
 * Provide it in the app's configuration (the app's own translation function, as in the example):
 *
 *     providers: [{ provide: KIT_PAGER_TEXTS, useValue: () => ({ label: kt('pager.label'), size: kt('pager.size'),
 *                                                                prev: kt('pager.prev'), next: kt('pager.next') }) }]
 */
export const KIT_PAGER_TEXTS = new InjectionToken<() => PagerTexts>('KIT_PAGER_TEXTS');
