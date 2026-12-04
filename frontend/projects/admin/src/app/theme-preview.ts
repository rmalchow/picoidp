import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import type { AppliedTheme } from './login-theme';

/**
 * <idp-theme-preview [theme]="applied">: a static picture of /login under a theme (admin-theming-ui
 * design Decision 9): the tab title, the header (logo, or mark and wordmark), the card with heading,
 * message, a field and the button in the accent, the background. Drawn from the values, never a frame;
 * nothing in it is focusable. Fixed light colours from static/idp.css's light palette, not the admin
 * app's tokens, which follow the admin's own light or dark mode.
 */
@Component({
  selector: 'idp-theme-preview',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <figure>
      <div class="frame" role="img" aria-label="Preview of the sign-in page" [style.--accent]="theme().accent">
        <div class="tab"><span class="dot" aria-hidden="true"></span><span class="title">{{ title() }}</span></div>
        <div class="page" [class.backdrop]="!!theme().background" [style.background-image]="bg()">
          <div class="top">
            @if (theme().logo; as l) {
              <img class="logo" [src]="l.url" [alt]="theme().wordmark" />
            } @else {
              <span class="brand"><span class="mark" aria-hidden="true"></span><span class="word">{{ theme().wordmark }}</span></span>
            }
          </div>
          <div class="card">
            <p class="heading">{{ theme().heading }}</p>
            @if (theme().message) { <p class="message">{{ theme().message }}</p> }
            <span class="field" aria-hidden="true"></span>
            <span class="button">Sign in</span>
          </div>
        </div>
      </div>
      <figcaption class="muted">Light colour scheme. In dark mode the background is darkened.</figcaption>
    </figure>
  `,
  styles: `
    :host { display: block; }
    figure { margin: 0; max-width: 36rem; }
    figcaption { margin-top: var(--space-2); font-size: var(--font-size-xs); }
    /* idp.css, light: page #f6f7f9, card #ffffff, border #dde1e7, text #161a20, muted #525b68. */
    .frame { border: 1px solid #dde1e7; border-radius: 10px; overflow: hidden; color: #161a20; background: #f6f7f9; user-select: none; }
    .tab { display: flex; align-items: center; gap: 0.4rem; height: 1.75rem; padding: 0 0.75rem; background: #e9ecf0; border-bottom: 1px solid #dde1e7; font-size: 0.75rem; }
    .dot { width: 0.6rem; height: 0.6rem; border-radius: 2px; background: #868f9c; flex: none; }
    .title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .page { aspect-ratio: 16 / 10; display: flex; flex-direction: column; background: #f6f7f9 center / cover no-repeat; }
    .top { display: flex; align-items: center; height: 2.75rem; padding: 0 0.9rem; flex: none; }
    .backdrop .top { background: rgb(255 255 255 / 0.85); }
    .logo { display: block; max-height: 1.75rem; max-width: 9rem; }
    .brand { display: inline-flex; align-items: center; gap: 0.4rem; font-weight: 700; font-size: 0.95rem; min-width: 0; }
    .word { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .mark { position: relative; flex: none; width: 1.25rem; height: 1.25rem; border-radius: 5px; background: var(--accent); }
    .mark::before, .mark::after { content: ''; position: absolute; left: 50%; background: #ffffff; }
    .mark::before { top: 0.28rem; width: 0.38rem; height: 0.38rem; margin-left: -0.19rem; border-radius: 50%; }
    .mark::after { top: 0.5rem; width: 0.22rem; height: 0.44rem; margin-left: -0.11rem; border-radius: 1px 1px 2px 2px; }
    .card {
      display: flex; flex-direction: column; gap: 0.45rem; width: min(15rem, 70%); margin: auto; padding: 0.9rem 1rem;
      background: #ffffff; border: 1px solid #dde1e7; border-radius: 8px; box-shadow: 0 1px 3px rgb(0 0 0 / 0.08);
    }
    .heading { margin: 0; font-weight: 700; font-size: 1rem; overflow-wrap: anywhere; }
    .message { margin: 0; font-size: 0.75rem; color: #525b68; white-space: pre-line; overflow-wrap: anywhere; }
    .field { display: block; height: 1.5rem; border: 1px solid #868f9c; border-radius: 5px; background: #ffffff; }
    .button { display: flex; align-items: center; justify-content: center; height: 1.6rem; border-radius: 5px; background: var(--accent); color: #ffffff; font-size: 0.75rem; font-weight: 600; }
  `,
})
export class ThemePreview {
  readonly theme = input.required<AppliedTheme>();
  /** The tab title /login has: "Sign in · <wordmark>". */
  protected readonly title = computed(() => `Sign in · ${this.theme().wordmark}`);
  protected readonly bg = computed(() => {
    const b = this.theme().background;
    return b ? `url("${b.url}")` : null;
  });
}
