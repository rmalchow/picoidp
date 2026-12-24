import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse, type HttpInterceptorFn } from '@angular/common/http';
import { inject, InjectionToken } from '@angular/core';
import { catchError, throwError } from 'rxjs';

/** Sends the browser to a URL. A token, so that tests can replace the navigation. */
export const GO_TO = new InjectionToken<(url: string) => void>('GO_TO', {
  providedIn: 'root',
  factory: () => {
    const loc = inject(DOCUMENT).location;
    return (url: string) => loc.assign(url);
  },
});

/** Any 401 from the admin API means no admin session: sign in to the administration again, returning to this page. */
export const unauthorized: HttpInterceptorFn = (req, next) => {
  const go = inject(GO_TO);
  const loc = inject(DOCUMENT).location;
  return next(req).pipe(
    catchError((err: unknown) => {
      if (err instanceof HttpErrorResponse && err.status === 401) {
        go('/admin/login?return=' + encodeURIComponent(loc.pathname + loc.search));
      }
      return throwError(() => err);
    }),
  );
};
