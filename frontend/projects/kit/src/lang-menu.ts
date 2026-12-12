import { HttpClient } from '@angular/common/http';
import {
  ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, inject, input, signal, viewChild,
} from '@angular/core';
import { LANGUAGES, type Lang, language, useLanguage } from './i18n';
import { Icon } from './icon';
import { menuKey } from './menu-keys';
import { KitT } from './messages';

/**
 * <idp-lang-menu save="/api/me" />: the language menu of the top bar, as on the sign-in pages
 * (language-menu): the current language in its own name, opening every offered language, each in its
 * own name, the current one ticked. A choice switches the app at once and is sent as { locale } with
 * PATCH to `save`, which stores it as the user's language and the browser's pick; a failed save keeps
 * the switch for this visit (i18n-profile design.md Decision 3). Keys as in the user menu.
 */
@Component({
  selector: 'idp-lang-menu',
  imports: [Icon, KitT],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:pointerdown)': 'outside($event)' },
  template: `
    <button
      #button
      type="button"
      class="cur"
      aria-haspopup="menu"
      [attr.aria-expanded]="open()"
      [attr.aria-label]="'lang.menu' | t: { name: current().name }"
      (click)="toggle()"
      (keydown)="buttonKey($event)"
    >
      <idp-icon name="languages" />
      <span class="name" [attr.lang]="current().tag">{{ current().name }}</span>
      <idp-icon class="caret" name="chevron-down" />
    </button>
    @if (open()) {
      <div #menu class="menu" role="menu" [attr.aria-label]="'lang.label' | t" (keydown)="menuKeys($event)">
        @for (l of languages; track l.tag) {
          <button type="button" role="menuitemradio" [attr.aria-checked]="l.tag === current().tag" [attr.lang]="l.tag" (click)="choose(l.tag)">
            {{ l.name }}
            @if (l.tag === current().tag) { <idp-icon class="tick" name="check" /> }
          </button>
        }
      </div>
    }
  `,
  styles: `
    :host { position: relative; display: inline-flex; }
    .cur {
      gap: var(--space-2); padding: 0 var(--space-2); min-height: 2.25rem;
      border-color: transparent; background: transparent; border-radius: var(--radius-pill);
      color: var(--color-text-muted); font-weight: 500;
    }
    .cur:hover, .cur[aria-expanded='true'] { background: var(--color-surface-hover); color: var(--color-text); }
    .caret { width: 0.9em; height: 0.9em; }
    .menu {
      position: absolute; top: calc(100% + var(--space-2)); inset-inline-end: 0; z-index: 40;
      min-width: 11rem; max-width: calc(100vw - 2 * var(--space-3)); padding: var(--space-1);
      background: var(--color-surface-raised); border: 1px solid var(--color-border);
      border-radius: var(--radius-l); box-shadow: var(--shadow-pop);
    }
    .menu button {
      display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); width: 100%;
      min-height: 2.25rem; padding: 0 var(--space-3); border: 0; border-radius: var(--radius-m);
      background: transparent; color: var(--color-text); font: inherit; font-weight: 400; cursor: pointer;
    }
    .menu button[aria-checked='true'] { font-weight: 500; }
    .menu button:hover, .menu button:focus-visible { background: var(--color-surface-hover); outline: none; box-shadow: none; }
    .tick { color: var(--color-link); }
    @media (max-width: 48rem) { .caret { display: none; } }
  `,
})
export class LangMenu {
  /** Where a choice is stored (PATCH { locale }); empty: not stored. */
  readonly save = input('');
  protected readonly languages = LANGUAGES;
  protected readonly current = computed(() => LANGUAGES.find((l) => l.tag === language()) ?? LANGUAGES[0]);
  protected readonly open = signal(false);
  private readonly http = inject(HttpClient, { optional: true });
  private readonly button = viewChild.required<ElementRef<HTMLButtonElement>>('button');
  private readonly menu = viewChild<ElementRef<HTMLElement>>('menu');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  protected choose(l: Lang): void {
    this.close(true);
    if (l === language()) return;
    useLanguage(l);
    if (this.save() && this.http) this.http.patch(this.save(), { locale: l }).subscribe({ error: () => undefined });
  }

  protected toggle(): void {
    if (this.open()) this.close(false);
    else this.show(false);
  }

  private show(focusCurrent: boolean): void {
    this.open.set(true);
    if (focusCurrent) {
      afterNextRender(() => (this.items().find((b) => b.getAttribute('aria-checked') === 'true') ?? this.items()[0])?.focus(), {
        injector: this.injector,
      });
    }
  }

  private close(refocus: boolean): void {
    if (!this.open()) return;
    this.open.set(false);
    if (refocus) this.button().nativeElement.focus();
  }

  private items(): HTMLElement[] {
    return [...(this.menu()?.nativeElement.querySelectorAll<HTMLElement>('[role=menuitemradio]') ?? [])];
  }

  protected buttonKey(e: KeyboardEvent): void {
    if (e.key === 'ArrowDown' || ((e.key === 'Enter' || e.key === ' ') && !this.open())) {
      e.preventDefault();
      this.show(true);
    } else if (e.key === 'Escape') {
      this.close(true);
    }
  }

  protected menuKeys(e: KeyboardEvent): void {
    menuKey(e, this.items(), () => this.close(true));
  }

  protected outside(e: Event): void {
    if (this.open() && !this.host.contains(e.target as Node)) this.close(false);
  }
}
