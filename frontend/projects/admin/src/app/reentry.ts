import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse, HttpResponse, type HttpInterceptorFn } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { GO_TO } from '@idp/shared';
import { catchError, tap, throwError } from 'rxjs';

/** The admin app's entry on its own origin (admin-session design). */
export const ADMIN_ENTRY = '/admin/login';

/** The sessionStorage key holding when the app last sent the browser to the entry on its own. */
export const ENTRY_MARK = 'idp-admin-entry';
/** No second automatic trip to the entry within this time: the entry came back without a session. */
export const ENTRY_LOOP_MS = 15_000;

/**
 * Whether the admin session ended under a write: the app then offers re-entry beside the kept form.
 * Whether the entry failed: a read answered 401 again right after the app sent the browser to the
 * entry, so the app shows a message instead of looping.
 */
@Injectable({ providedIn: 'root' })
export class Reentry {
  readonly needed = signal(false);
  readonly failed = signal(false);
  /** Re-entry in a new tab, which lands on the Overview; this tab keeps its form. */
  readonly href = ADMIN_ENTRY + '?return=' + encodeURIComponent('/admin/');
  private readonly storage = inject(DOCUMENT).defaultView?.sessionStorage;

  /** Whether the app may send the browser to the entry now; marks the trip when it may. */
  mayEnter(now = Date.now()): boolean {
    try {
      const last = Number(this.storage?.getItem(ENTRY_MARK));
      if (last && now - last >= 0 && now - last < ENTRY_LOOP_MS) return false;
      this.storage?.setItem(ENTRY_MARK, String(now));
    } catch {
      // no storage (blocked): no loop guard, the entry as before
    }
    return true;
  }
}

/**
 * The admin session ended (401). A read goes to the entry at once, returning to the current path:
 * nothing typed is lost by that; but not twice within ENTRY_LOOP_MS, which would loop (the entry
 * came back without a session), so the app says so instead. A write keeps the page as it is, form and all, and raises the
 * re-entry banner; the next successful request lowers it.
 */
export const adminUnauthorized: HttpInterceptorFn = (req, next) => {
  const go = inject(GO_TO);
  const reentry = inject(Reentry);
  const path = inject(DOCUMENT).location.pathname;
  return next(req).pipe(
    tap((ev) => {
      if (ev instanceof HttpResponse && reentry.needed()) reentry.needed.set(false);
    }),
    catchError((err: unknown) => {
      if (err instanceof HttpErrorResponse && err.status === 401) {
        if (req.method !== 'GET' && req.method !== 'HEAD') reentry.needed.set(true);
        else if (reentry.mayEnter()) go(ADMIN_ENTRY + '?return=' + encodeURIComponent(path));
        else reentry.failed.set(true);
      }
      return throwError(() => err);
    }),
  );
};
