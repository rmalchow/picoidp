import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { type TopBarUser, UserMenu } from './user-menu';

export type { TopBarUser } from './user-menu';

/**
 * <idp-top-bar brand="PicoIDP" href="/admin/" sub="Administration" [user]="…" profileHref="…" adminHref="…">middle</idp-top-bar>:
 * what the app projects as `[leading]` (a menu button), the brand with its mark, whatever the
 * app projects, and the user menu (Administration or My profile, the theme switch, Sign out).
 * On a wide window the projected middle (the admin search) is centred on the whole bar, as far as brand
 * and menu leave room; narrower, it fills the space between them.
 */
@Component({
  selector: 'idp-top-bar',
  imports: [UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <header class="top">
      <div class="start">
        <ng-content select="[leading]" />
        <a class="brand" [href]="href()" [attr.aria-label]="sub() ? brand() + ', ' + sub() : brand()">
          <svg class="brand-mark" viewBox="12 9.422 23.136 23.136" fill="currentColor" aria-hidden="true" focusable="false"><path fill-rule="evenodd" d="M15 9.422H32.136A3 3 0 0 1 35.136 12.422V29.557A3 3 0 0 1 32.136 32.557H15A3 3 0 0 1 12 29.557V12.422A3 3 0 0 1 15 9.422ZM20.168 13.574H26.968A1.4 1.4 0 0 1 28.368 14.974V14.974A1.4 1.4 0 0 1 26.968 16.374H20.168A1.4 1.4 0 0 1 18.768 14.974V14.974A1.4 1.4 0 0 1 20.168 13.574Z"/></svg>
          @if (sub()) { <span class="sub">{{ sub() }}</span> }
        </a>
      </div>
      <div class="middle"><ng-content /></div>
      <div class="end">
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
    }
    .brand {
      display: inline-flex; align-items: center; gap: var(--space-2); flex: none;
      font-weight: 700; font-size: var(--font-size-l); letter-spacing: -0.02em; line-height: 1;
      color: var(--color-text); text-decoration: none;
    }
    .sub { font-weight: 500; font-size: var(--font-size-m); color: var(--color-text-muted); letter-spacing: 0; }
    /* The built-in logo (docs/brand/builtin-logo.svg, verbatim: check.sh), in the primary colour. */
    .brand-mark { display: block; height: 1.5rem; width: auto; aspect-ratio: 1; flex: none; color: var(--color-primary); }
    .start { display: flex; align-items: center; gap: inherit; flex: none; }
    .middle { flex: 1; display: flex; align-items: center; justify-content: flex-end; gap: var(--space-3); min-width: 0; }
    .end { display: flex; align-items: center; justify-content: flex-end; flex: none; }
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
  readonly brand = input('PicoIDP');
  readonly href = input.required<string>();
  readonly sub = input<string>();
  readonly user = input<TopBarUser | null>(null);
  /** Where the menu's "My profile" leads. */
  readonly profileHref = input('');
  /** Where the menu's "Administration" leads. */
  readonly adminHref = input('');
  /** Sign out without the confirmation page, by posting here (UserMenu.signOutAction). */
  readonly signOutAction = input('');
}
