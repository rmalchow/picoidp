import { DestroyRef, inject } from '@angular/core';

/** A debounced call, created in a field initialiser: `call(…)` runs fn 250 ms after the last call; `cancel()` drops a pending one, as leaving the view does. */
export function debounced<A extends unknown[]>(fn: (...args: A) => unknown): { call(...args: A): void; cancel(): void } {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const cancel = () => clearTimeout(timer);
  inject(DestroyRef).onDestroy(cancel);
  return {
    call: (...args) => {
      cancel();
      timer = setTimeout(() => fn(...args), 250);
    },
    cancel,
  };
}
