import { computed, signal } from '@angular/core';

/** A page of a cursor listing: `next` is the cursor of the following page, null at the end; `total` counts every match. */
export interface Page<T> {
  items: T[];
  next: string | null;
  total?: number;
}

/** The page sizes the pager offers; a list starts at PAGE_SIZE unless its caller passes another size. */
export const PAGE_SIZES = [10, 25, 50, 100] as const;
export const PAGE_SIZE = 25;

/**
 * A 400 that names the cursor (`after` or `before`): the row of the cursor is gone or no longer matches. The error is an
 * HttpErrorResponse, read by its shape (`status`, and the body's `field`), so this file needs no Angular http import.
 */
function isCursorRefusal(err: unknown): boolean {
  if (typeof err !== 'object' || err === null || !('status' in err) || err.status !== 400) return false;
  const body = 'error' in err ? err.error : null;
  const field = typeof body === 'object' && body !== null && 'field' in body ? body.field : undefined;
  return field === 'after' || field === 'before';
}

/** Fetches one page of `limit` items: the first without a cursor, the next ones with the previous page's `next`. */
export type Fetch<T> = (cursor: string | undefined, limit: number) => Promise<Page<T>>;

/**
 * Cursor paging (design Decision 18) shown as numbered pages: the current page's items, its number, whether
 * a previous and a next page exist, and the total. The cursors of the pages before the current one are kept,
 * so "previous" fetches by cursor too. `load` starts over at page 1 (an answer to an earlier request is
 * dropped); a 400 naming the cursor (its row is gone or no longer matches) starts over at page 1 as well.
 */
export class Paging<T> {
  readonly items = signal<T[]>([]);
  readonly next = signal<string | null>(null);
  readonly total = signal<number | null>(null);
  readonly loading = signal(false);
  /** The error of the last failed request, as thrown (the caller reads its message); null when none. */
  readonly error = signal<unknown>(null);
  /** The current page, from 1. */
  readonly page = signal(1);
  readonly size = signal<number>(PAGE_SIZE);
  readonly hasPrev = computed(() => this.page() > 1);
  readonly hasNext = computed(() => this.next() != null);
  /** The position of the page's first item, from 1 (0 on an empty page). */
  readonly from = computed(() => (this.items().length ? (this.page() - 1) * this.size() + 1 : 0));
  readonly to = computed(() => (this.page() - 1) * this.size() + this.items().length);
  private fetch: Fetch<T> | null = null;
  /** The cursor of each page up to the current one: [0] is page 1's (none). */
  private cursors: (string | undefined)[] = [undefined];
  private seq = 0;

  /** size: the list's first page size (My profile's lists start at 10). */
  constructor(size: number = PAGE_SIZE) {
    this.size.set(size);
  }

  /** Starts over at page 1 with fetch (or the last one). The shown items stay until the answer arrives. */
  load(fetch: Fetch<T> | null = this.fetch): Promise<void> {
    this.fetch = fetch;
    this.page.set(1);
    return this.go(0, true);
  }

  /** Fetches the current page again, keeping the shown items until the answer (after a change to the list). */
  reload(): Promise<void> {
    return this.go(this.page() - 1);
  }

  prev(): Promise<void> {
    return this.hasPrev() && !this.loading() ? this.go(this.page() - 2) : Promise.resolve();
  }

  forward(): Promise<void> {
    const cursor = this.next();
    if (!cursor || this.loading()) return Promise.resolve();
    this.cursors = [...this.cursors.slice(0, this.page()), cursor];
    return this.go(this.page());
  }

  /** A new page size starts over at page 1. */
  resize(size: number): Promise<void> {
    this.size.set(size);
    return this.load();
  }

  /**
   * Fetches the page at index (from 0) by its cursor and makes it the current one. The shown items stay until the
   * answer replaces them; a `fresh` start (load) clears them only when the request fails, as it always did.
   */
  private async go(index: number, fresh = false): Promise<void> {
    const fetch = this.fetch;
    if (!fetch) return;
    const seq = ++this.seq;
    const cursor = this.cursors[index];
    this.loading.set(true);
    this.error.set(null);
    try {
      const p = await fetch(cursor, this.size());
      if (seq !== this.seq) return;
      if (!p.items.length && !p.next && index > 0) {
        // The page emptied (its last items were removed): show the one before it.
        await this.go(index - 1);
        return;
      }
      this.cursors = this.cursors.slice(0, index + 1);
      this.page.set(index + 1);
      this.items.set(p.items);
      this.next.set(p.next);
      if (p.total != null) this.total.set(p.total);
    } catch (err) {
      if (seq !== this.seq) return;
      if (cursor && isCursorRefusal(err)) {
        await this.load(fetch);
        return;
      }
      if (fresh) {
        this.items.set([]);
        this.total.set(null);
        this.next.set(null);
      }
      this.error.set(err);
    } finally {
      if (seq === this.seq) this.loading.set(false);
    }
  }
}
