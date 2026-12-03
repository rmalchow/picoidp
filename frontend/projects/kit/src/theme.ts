import { Injectable, computed, signal } from '@angular/core';

export type ThemeMode = 'light' | 'dark';

const KEY = 'idp.theme';

/**
 * Light or dark. Until the user picks one (nothing stored) the app follows the system's preference,
 * live; a pick is stored and wins from then on. Storage access is best effort: without it the pick
 * lasts until reload.
 */
@Injectable({ providedIn: 'root' })
export class Theme {
  /** The stored pick; null: follow the system. */
  readonly choice = signal<ThemeMode | null>(read());
  private readonly system = signal<ThemeMode>('light');
  /** The mode shown now. */
  readonly mode = computed<ThemeMode>(() => this.choice() ?? this.system());

  constructor() {
    if (typeof matchMedia === 'function') {
      const mq = matchMedia('(prefers-color-scheme: dark)');
      this.system.set(mq.matches ? 'dark' : 'light');
      mq.addEventListener?.('change', (e) => this.system.set(e.matches ? 'dark' : 'light'));
    }
    apply(this.choice());
  }

  /** Switches to the other mode and keeps it. */
  toggle(): void {
    const next: ThemeMode = this.mode() === 'dark' ? 'light' : 'dark';
    this.choice.set(next);
    apply(next);
    try {
      localStorage.setItem(KEY, next);
    } catch {
      // storage unavailable
    }
  }
}

/** The stored pick; anything else (a `system` from an older build included) means "not chosen". */
function read(): ThemeMode | null {
  try {
    const v = localStorage.getItem(KEY);
    return v === 'light' || v === 'dark' ? v : null;
  } catch {
    return null;
  }
}

/** Without a pick data-theme stays unset, so the tokens follow prefers-color-scheme. */
function apply(choice: ThemeMode | null): void {
  const el = document.documentElement;
  if (choice) el.setAttribute('data-theme', choice);
  else el.removeAttribute('data-theme');
}
