import { HttpClient } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { LANGUAGES, type Lang, language, useLanguage } from './i18n';
import { KitLangMenu } from '@shared-ui';
import { kt } from './messages';

/**
 * <idp-lang-menu save="/api/me" />: picoidp's language menu in the top bar. The shared menu (kit-lang-menu) draws it;
 * this wrapper supplies the offered languages, the words, and the save: a choice switches the app at once and is sent
 * as { language } with PATCH to `save`, which stores it as the user's language and the browser's pick; a failed save
 * keeps the switch for this visit (i18n-profile design.md Decision 3).
 */
@Component({
  selector: 'idp-lang-menu',
  imports: [KitLangMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<kit-lang-menu [languages]="languages" [current]="language()" [buttonLabel]="buttonLabel()" [menuLabel]="menuLabel()" (choose)="choose($event)" />`,
})
export class LangMenu {
  /** Where a choice is stored (PATCH { language } on /api/me, or on /api/session in the admin app); empty: not stored. */
  readonly save = input('');
  protected readonly languages = LANGUAGES;
  protected readonly language = language;
  protected readonly buttonLabel = () => kt('lang.menu', { name: LANGUAGES.find((l) => l.tag === language())?.name ?? '' });
  protected readonly menuLabel = () => kt('lang.label');
  private readonly http = inject(HttpClient, { optional: true });

  protected choose(tag: string): void {
    const l = tag as Lang;
    if (l === language()) return;
    useLanguage(l);
    if (this.save() && this.http) this.http.patch(this.save(), { language: l }).subscribe({ error: () => undefined });
  }
}
