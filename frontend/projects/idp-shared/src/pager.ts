import { KIT_PAGER_TEXTS } from '@shared-ui';
import { kt } from './messages';

/**
 * The pager's words, from the kit's translations (kit.json: pager.label, pager.size, pager.prev, pager.next). Every app
 * provides it once in its configuration; the shared pager (kit-pager) reads it and draws no words of its own.
 */
export const kitPagerTexts = {
  provide: KIT_PAGER_TEXTS,
  useValue: () => ({ label: kt('pager.label'), size: kt('pager.size'), prev: kt('pager.prev'), next: kt('pager.next') }),
};
