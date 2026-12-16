import { DOCUMENT } from '@angular/common';
import { HttpErrorResponse, type HttpInterceptorFn } from '@angular/common/http';
import { InjectionToken, inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';
import { apiText, kt } from './messages';

/** Sends the browser to a URL; a token so that tests can replace the navigation. */
export const GO_TO = new InjectionToken<(url: string) => void>('GO_TO', {
  providedIn: 'root',
  factory: () => {
    const loc = inject(DOCUMENT).location;
    return (url: string) => loc.assign(url);
  },
});

/** Any 401 from the API means the session is gone: sign in again, returning to the current path. */
export const unauthorized: HttpInterceptorFn = (req, next) => {
  const go = inject(GO_TO);
  const path = inject(DOCUMENT).location.pathname;
  return next(req).pipe(
    catchError((err: unknown) => {
      if (err instanceof HttpErrorResponse && err.status === 401) {
        go('/login?return=' + encodeURIComponent(path));
      }
      return throwError(() => err);
    }),
  );
};

/** The error shape of the idp's APIs, plus Retry-After for 429: the code and reason the server sent, and the message in the current language (apiText). */
export interface ApiError {
  status: number;
  error: string;
  reason?: string;
  message: string;
  field?: string;
  retryAfter?: number;
}

export function apiError(e: unknown): ApiError {
  if (e instanceof HttpErrorResponse) {
    const body = (e.error ?? {}) as Partial<ApiError>;
    const retry = Number(e.headers?.get('Retry-After'));
    return {
      status: e.status,
      error: body.error ?? 'error',
      reason: body.reason,
      message: apiText(body.error ?? 'error', body.reason),
      field: body.field,
      retryAfter: Number.isFinite(retry) && retry > 0 ? retry : undefined,
    };
  }
  return { status: 0, error: 'error', message: kt('api.error') };
}
