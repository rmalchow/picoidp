import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Brand, type ThemeBrand } from './brand-mark';
import { LANGUAGES } from './i18n';
import { LangMenu } from './lang-menu';
import { type TopBarUser, UserMenu } from './user-menu';

/**
 * <idp-top-bar [brand]="…" href="/admin/" sub="Administration" [user]="…" profileHref="…" adminHref="…" languageSave="/api/me">middle</idp-top-bar>:
 * what the app projects as `[leading]` (a menu button), the default theme's brand (Brand), whatever the
 * app projects, the language menu (LangMenu, with more than one language) and the user menu
 * (Administration or My profile, the theme switch, Sign out). The sign-in
 * pages draw the same bar (backend/internal/web/templates/layout.html, static/idp.css; one-top-bar):
 * change both, the tokens are held equal by backend/scripts/check.sh.
 * On a wide window the projected middle (the admin search) is centred on the whole bar, as far as brand
 * and menu leave room; narrower, it fills the space between them.
 */
@Component({
  selector: 'idp-top-bar',
  imports: [Brand, LangMenu, UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <header class="top" [class.bar-follow]="barStyle() === 'follow'" [class.bar-dark]="barStyle() === 'dark'"
      [class.bar-accent]="barStyle() === 'accent'" [attr.data-plate]="brand()?.logo_plate ?? 'none'">
      <div class="start">
        <ng-content select="[leading]" />
        <a class="brand" [href]="href()" [attr.aria-label]="sub() ? name() + ', ' + sub() : name()">
          <idp-brand [brand]="brand()" />
          @if (sub()) { <span class="sub">{{ sub() }}</span> }
        </a>
      </div>
      <div class="middle"><ng-content /></div>
      <div class="end">
        @if (languages > 1) { <idp-lang-menu [save]="languageSave()" /> }
        @if (user(); as u) {
          <idp-user-menu [user]="u" [profileHref]="profileHref()" [adminHref]="adminHref()" [signOutAction]="signOutAction()" />
        }
      </div>
    </header>
  `,
  styles: `
    :host { display: block; }
    .top {
      display: flex; align-items: center; gap: var(--space-3);
      height: var(--topbar-height); padding: 0 var(--space-4);
      background: var(--color-topbar-bg); border-bottom: 1px solid var(--color-border);
      box-shadow: var(--shadow-topbar); position: relative; z-index: 1;
    }
    /* The brand's name ("PicoIDP" or the wordmark) and the app's name share a baseline (Brand ends at it). */
    .brand {
      display: inline-flex; align-items: baseline; gap: var(--space-2); min-width: 0;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1;
      color: var(--color-text); text-decoration: none;
    }
    .sub { font-weight: 500; font-size: var(--font-size-m); color: var(--color-text-muted); letter-spacing: 0; }
    .start { display: flex; align-items: center; gap: inherit; flex: 0 1 auto; min-width: 0; }
    .middle { flex: 1; display: flex; align-items: center; justify-content: flex-end; gap: var(--space-3); min-width: 0; }
    .end { display: flex; align-items: center; justify-content: flex-end; gap: var(--space-2); flex: none; }
    /*
     * Wide: three columns, the outer two equal, so the middle (at most the search's 26rem) sits at the bar's
     * centre. Never narrower than their content: a long user name pushes the search off centre, never over it.
     * Same breakpoint as admin live-search.ts (media queries cannot read custom properties).
     */
    @media (min-width: 60rem) {
      .top { display: grid; grid-template-columns: minmax(max-content, 1fr) minmax(0, 26rem) minmax(max-content, 1fr); }
      .middle { justify-content: center; }
      .end { grid-column: 3; }
    }
    @media (max-width: 40rem) { .sub { display: none; } .top { gap: var(--space-2); padding: 0 var(--space-3); } }
  `,
})
export class TopBar {
  /** The default theme's brand; null (not loaded, or none): the built-in mark. */
  readonly brand = input<ThemeBrand | null>(null);
  protected readonly name = computed(() => this.brand()?.wordmark || 'PicoIDP');
  readonly href = input.required<string>();
  readonly sub = input<string>();
  readonly user = input<TopBarUser | null>(null);
  /** Where the menu's "My profile" leads. */
  readonly profileHref = input('');
  /** Where the menu's "Administration" leads. */
  readonly adminHref = input('');
  /** Sign out without the confirmation page, by posting here (UserMenu.signOutAction). */
  readonly signOutAction = input('');
  /** Where the language menu stores a choice (LangMenu.save). */
  readonly languageSave = input('');
  protected readonly languages = LANGUAGES.length;
  /** The bar's style from the default theme: follow the colour scheme (the built-in), dark or accent (topbar-style). */
  protected readonly barStyle = computed(() => this.brand()?.topbar ?? 'follow');
}
