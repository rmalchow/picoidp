import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Brand, type ThemeBrand } from './brand-mark';

/**
 * <kit-top-bar name="…" href="…" sub="…" [brand]="…">middle</kit-top-bar>: the bar an app's screens
 * sit under. Its slots: `[leading]` (a menu button, first), the brand (Brand, the theme's look, or the built-in mark),
 * the default slot (the middle: an app's search, centred on a wide window as far as brand and menus leave room; narrower,
 * it fills the space between them), and `[end]` (the right-hand group: the caller's language and user menus). The
 * caller supplies the menus, so this component imports no menu of its own. `name` is the product's name, shown when the
 * theme sets no wordmark and used for the brand's text alternative.
 *
 * The sign-in pages draw the same bar (backend/internal/web/templates/layout.html; one-top-bar): change both.
 */
@Component({
  selector: 'kit-top-bar',
  imports: [Brand],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (skipLabel()) { <a class="kit-skip" [href]="'#' + skipTarget()">{{ skipLabel() }}</a> }
    <header class="top" [class.bar-follow]="barStyle() === 'follow'" [class.bar-dark]="barStyle() === 'dark'"
      [class.bar-accent]="barStyle() === 'accent'">
      <div class="start">
        <ng-content select="[leading]" />
        <a class="brand" [href]="href()" [attr.aria-label]="sub() ? title() + ', ' + sub() : title()">
          <kit-brand [brand]="brand()" [name]="name()" />
          @if (sub()) { <span class="sub">{{ sub() }}</span> }
        </a>
      </div>
      <div class="middle"><ng-content /></div>
      <div class="end"><ng-content select="[end]" /></div>
    </header>
  `,
  styles: `
    /* The bar stays at the top of the window while the page scrolls. */
    :host { display: block; position: sticky; top: 0; z-index: 10; }
    .top {
      display: flex; align-items: center; gap: var(--space-3);
      height: var(--topbar-height); padding: 0 var(--space-4);
      background: var(--color-topbar-bg); border-bottom: 1px solid var(--color-border);
      box-shadow: var(--shadow-topbar); position: relative; z-index: 1;
    }
    /* The skip link: hidden until it takes the keyboard focus, then the first thing on the page. */
    .kit-skip { position: absolute; left: var(--space-2); top: var(--space-2); z-index: 20; transform: translateY(-200%); padding: var(--space-2) var(--space-3); border-radius: var(--radius-m); background: var(--color-surface); color: var(--color-text); }
    .kit-skip:focus { transform: none; }
    /* The brand's name (the product name or the wordmark) and the app's name share a baseline (Brand ends at it). */
    .brand {
      display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0;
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
     * Same breakpoint as the admin's live search (media queries cannot read custom properties).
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
  /** The product's name: the fallback for the brand's text and the bar's label. */
  readonly name = input('');
  protected readonly title = computed(() => this.brand()?.wordmark || this.name());
  /** Where the brand leads. */
  readonly href = input.required<string>();
  /** The app's name beside the brand (its subtitle), shown from 40rem up. */
  readonly sub = input<string>();
  /** The skip link's text (the app's words); none when empty. */
  readonly skipLabel = input('');
  /** The id of the content the skip link jumps to. */
  readonly skipTarget = input('main');
  /** The bar's style from the default theme: follow the colour scheme (the built-in), dark or accent (topbar-style). */
  protected readonly barStyle = computed(() => this.brand()?.topbar ?? 'follow');
}
