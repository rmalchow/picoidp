import { effect, untracked, type WritableSignal } from '@angular/core';

/** How long a success notice stays on the page: 10 seconds. */
export const NOTICE_MS = 10_000;

/** The tone of a notice; a plain string notice is a success. */
export function noticeTone(n: string | { tone: string }): string {
  return typeof n === 'string' ? 'ok' : n.tone;
}

/**
 * Clears a notice after NOTICE_MS when it is not an error: the success ("X was added") goes away by itself, an error
 * stays until the person dismisses it. Only a notice still showing is cleared, so a newer one is never removed.
 * Call it in a field initialiser of a component (it needs an injection context):
 *   private readonly autoClear = autoClearNotice(this.notice, noticeTone);
 */
export function autoClearNotice<T>(notice: WritableSignal<T | null>, tone: (n: T) => string): void {
  effect((onCleanup) => {
    const n = notice();
    if (n === null || tone(n) === 'bad') return;
    const id = setTimeout(() => {
      if (untracked(notice) === n) notice.set(null);
    }, NOTICE_MS);
    onCleanup(() => clearTimeout(id));
  });
}
