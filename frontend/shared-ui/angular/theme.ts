import { InjectionToken, Injectable, computed, inject, signal } from '@angular/core';

type ThemeMode = 'light' | 'dark';

/**
 * The key the stored pick is kept under in localStorage. The apps provide the key the sign-in pages read (scheme.js),
 * so that the choice carries over; this default is for a build that provides none.
 */
export const THEME_KEY = new InjectionToken<string>('THEME_KEY', { providedIn: 'root', factory: () => 'kit.theme' });
/** The query parameter a link to the other app carries the pick in (the apps live on two hosts). */
const PARAM = 'theme';

/**
 * Light or dark. Until the user picks one (nothing stored) the app follows the system's preference,
 * live; a pick is stored and wins from then on. Storage is per host, so links between the profile and
 * admin apps carry the pick as `?theme=` (`link`), which the receiving app stores and removes from
 * its URL. Storage access is best effort: without it the pick lasts until reload.
 */
@Injectable({ providedIn: 'root' })
export class Theme {
  /** The stored pick; null: follow the system. */
  private readonly key = inject(THEME_KEY);
  readonly choice = signal<ThemeMode | null>(carried() ?? read(this.key));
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
    const c = this.choice();
    if (c) store(this.key, c);
  }

  /** href with the pick, for a link to the other app; unchanged while nothing is picked. */
  link(href: string): string {
    const c = this.choice();
    if (!c || !href) return href;
    const u = new URL(href, location.href);
    u.searchParams.set(PARAM, c);
    return u.origin === location.origin ? u.pathname + u.search + u.hash : u.toString();
  }

  /** Switches to the other mode and keeps it. */
  toggle(): void {
    const next: ThemeMode = this.mode() === 'dark' ? 'light' : 'dark';
    this.choice.set(next);
    apply(next);
    store(this.key, next);
  }
}

function store(key: string, mode: ThemeMode): void {
  try {
    localStorage.setItem(key, mode);
  } catch {
    // storage unavailable
  }
}

/** A pick carried in the URL by the other app's link, removed from the address bar once read. */
function carried(): ThemeMode | null {
  try {
    const u = new URL(location.href);
    const v = u.searchParams.get(PARAM);
    if (v === null) return null;
    u.searchParams.delete(PARAM);
    history.replaceState(history.state, '', u.pathname + u.search + u.hash);
    return v === 'light' || v === 'dark' ? v : null;
  } catch {
    return null;
  }
}

/** The stored pick; anything else (a `system` from an older build included) means "not chosen". */
function read(key: string): ThemeMode | null {
  try {
    const v = localStorage.getItem(key);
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
