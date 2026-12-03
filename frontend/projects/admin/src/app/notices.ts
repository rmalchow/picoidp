import { Injectable, inject, signal } from '@angular/core';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';

/**
 * The one success notice (design Decision 15): cleared on every navigation, tab switches included,
 * and when the next action starts. `carry` hands a notice over to the view a navigation opens.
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
        else this.message.set(null);
      });
  }

  /** Shows a notice now. */
  say(message: string): void {
    this.carried = false;
    this.message.set(message);
  }

  /** Shows a notice that survives exactly the next navigation (never a secret). */
  carry(message: string): void {
    this.carried = true;
    this.message.set(message);
  }

  /** Called by every action before its request. */
  clear(): void {
    this.carried = false;
    this.message.set(null);
  }
}
