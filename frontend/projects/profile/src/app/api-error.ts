import { HttpErrorResponse } from '@angular/common/http';
import { kt, type KitKey } from '@idp/i18n/kit';

/** The error shape of the idp's APIs: the code and reason the server sent, and a message to show. */
export interface ApiError {
  status: number;
  error: string;
  reason?: string;
  message: string;
  field?: string;
  retryAfter?: number;
}

/**
 * The error codes the profile sections can meet. Each has its line in the kit catalogue as `api.<code>`; a code not
 * listed here shows the generic line (`api.error`).
 */
const CODES = new Set([
  'bad_request',
  'not_found',
  'forbidden',
  'throttled',
  'conflict',
  'username_taken',
  'email_taken',
  'email_admin_only',
  'names_only',
  'requested',
  'member',
  'not_member',
  'too_large',
]);

/** The line for the first of the codes the page lists, or the generic line. */
function lineFor(...codes: (string | undefined)[]): string {
  const code = codes.find((c) => c !== undefined && CODES.has(c));
  return code ? kt(`api.${code}` as KitKey) : kt('api.error');
}

/** Turns a failed request into an ApiError with a message to show. Anything that is not an HTTP error reads as no answer. */
export function apiError(e: unknown): ApiError {
  if (e instanceof HttpErrorResponse) {
    const body = (e.error ?? {}) as Partial<ApiError>;
    const retry = Number(e.headers?.get('Retry-After'));
    const code = body.error ?? 'error';
    return {
      status: e.status,
      error: code,
      reason: body.reason,
      message: e.status === 0 ? kt('api.no_answer') : lineFor(body.reason, code),
      field: body.field,
      retryAfter: Number.isFinite(retry) && retry > 0 ? retry : undefined,
    };
  }
  return { status: 0, error: 'error', message: kt('api.no_answer') };
}
