import { signal } from '@angular/core';
import { apiError } from '@idp/kit';
import type { Page } from './admin-api';

/** Fetches one page: the first without a cursor, the next ones with the previous page's `next`. */
export type Fetch<T> = (cursor: string | undefined) => Promise<Page<T>>;

/**
 * Cursor paging (design Decision 18): the loaded items, the cursor of the next page and the total.
 * `load` starts over (an answer to an earlier `load` is dropped); `more` appends the next page; a 400
 * naming the cursor (its row is gone or no longer matches) starts over from the first page.
 */
export class Paging<T> {
  readonly items = signal<T[]>([]);
  readonly next = signal<string | null>(null);
  readonly total = signal<number | null>(null);
  readonly loading = signal(false);
  readonly error = signal<string | null>(null);
  private fetch: Fetch<T> | null = null;
  private seq = 0;

  /** Starts over with fetch (or the last one), from the first page. */
  load(fetch: Fetch<T> | null = this.fetch, keep = false): Promise<void> {
    this.fetch = fetch;
    if (!keep) {
      this.items.set([]);
      this.total.set(null);
    }
    this.next.set(null);
    return this.page(undefined);
  }

  /** Appends the next page, if there is one. */
  more(): Promise<void> {
    const cursor = this.next();
    return cursor && !this.loading() ? this.page(cursor) : Promise.resolve();
  }

  private async page(cursor: string | undefined): Promise<void> {
    const fetch = this.fetch;
    if (!fetch) return;
    const seq = ++this.seq;
    this.loading.set(true);
    this.error.set(null);
    try {
      const p = await fetch(cursor);
      if (seq !== this.seq) return;
      this.items.update((have) => (cursor ? [...have, ...p.items] : p.items));
      this.next.set(p.next);
      if (p.total != null) this.total.set(p.total);
    } catch (err) {
      if (seq !== this.seq) return;
      const e = apiError(err);
      if (cursor && e.status === 400 && (e.field === 'after' || e.field === 'before')) {
        await this.load(fetch);
        return;
      }
      this.error.set(e.message);
    } finally {
      if (seq === this.seq) this.loading.set(false);
    }
  }
}
