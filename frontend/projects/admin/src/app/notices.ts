import { Injectable, inject, signal } from '@angular/core';
import { NavigationEnd, Router } from '@angular/router';
import { apiError } from '@idp/shared';
import { filter } from 'rxjs';

/**
 * The one success notice, shown in the page head's notice row, in flow between the head and the content, with
 * role="status" (D13, ci-ux 6.1.10, picorules ci-ux 4.9). It stays until the
 * person dismisses it, navigates (tab switches included) or starts the next action: never on a timer, so
 * a message is not gone before it is read. `carry` hands a notice over to the view a navigation opens.
 * Errors are not notices: they stay next to the form that failed.
 */
@Injectable({ providedIn: 'root' })
export class Notices {
  readonly message = signal<string | null>(null);
  private carried = false;

  constructor() {
    inject(Router)
      .events.pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe(() => {
        if (this.carried) this.carried = false;
        else this.clear();
      });
  }

  /** Shows a notice now. */
  say(message: string): void {
    this.carried = false;
    this.show(message);
  }

  /** Shows a notice that survives exactly the next navigation (never a secret). */
  carry(message: string): void {
    this.carried = true;
    this.show(message);
  }

  /** Called by every action before its request. */
  clear(): void {
    this.carried = false;
    this.message.set(null);
  }

  private show(message: string): void {
    this.message.set(message);
  }
}

/**
 * A view's actions (design Decision 15), created in a field initialiser: `run` clears the notice and the error,
 * is `busy` while fn runs, and puts a failure's message in `error`, beside the form, or hands it to `fail`
 * (which then leaves `error` alone). It answers whether fn succeeded.
 */
export class Action {
  private readonly notices = inject(Notices);
  readonly busy = signal(false);
  readonly error = signal<string | null>(null);

  async run(fn: () => Promise<unknown>, fail?: (message: string) => void): Promise<boolean> {
    this.notices.clear();
    this.busy.set(true);
    if (!fail) this.error.set(null);
    try {
      await fn();
      return true;
    } catch (err) {
      (fail ?? ((m) => this.error.set(m)))(apiError(err).message);
      return false;
    } finally {
      this.busy.set(false);
    }
  }
}
