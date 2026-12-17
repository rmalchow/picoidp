import {
  ChangeDetectionStrategy, Component, DestroyRef, Directive, ElementRef, TemplateRef, computed, contentChild, inject, input, model,
  output, signal, viewChild,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';

/** <ng-template kitComboboxOption let-o>: how one match is drawn. Without it a match is drawn as its text. */
@Directive({ selector: 'ng-template[kitComboboxOption]' })
export class ComboboxOption<T> {
  readonly template = inject<TemplateRef<{ $implicit: T }>>(TemplateRef);
}

let nextId = 0;

/** How long the reader must stop typing before the search runs (the reference's 250 ms). */
const PAUSE = 250;

/**
 * <kit-combobox>: a text field that lists the matches of a search while the reader types (openspec
 * shared-ui "One combobox, with the keyboard behaviour of the reference"). The keys: ArrowDown and ArrowUp
 * open the list and move the active row, with wrap-around; Home and End move to the first and last row while
 * it is open; Enter picks the active row, and with none it emits `submitted` with the text and submits no form;
 * Escape closes, and a second Escape clears; Tab closes without picking anything. Focus stays in the field:
 * the active row is named by aria-activedescendant. Typing searches after a pause, the first row becomes
 * active, and an answer for an older text is dropped. Focus and a click open the list and run the search, when the text
 * meets the minimum length (the list stays closed below it).
 *
 * The field is the element's own <input>; anything projected after it (a key hint, an icon) sits beside it.
 * The list is drawn under the field, absolutely placed, so the host needs position: relative (the class
 * kit-search gives it). Its texts are inputs: the caller passes them translated.
 */
@Component({
  selector: 'kit-combobox',
  imports: [NgTemplateOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<input
      #input
      type="search"
      role="combobox"
      maxlength="100"
      autocomplete="off"
      aria-autocomplete="list"
      [id]="id"
      [placeholder]="placeholder()"
      [attr.aria-label]="label()"
      [attr.aria-expanded]="listed()"
      [attr.aria-controls]="listed() ? id + '-list' : null"
      [attr.aria-activedescendant]="listed() && count() ? id + '-o' + active() : null"
      [value]="query()"
      (input)="type($any($event.target).value)"
      (keydown)="key($event)"
      (focus)="show()"
      (click)="show()"
      (blur)="close()"
    />@if (clearLabel() && query()) {
      <button type="button" class="clear" [attr.aria-label]="clearLabel()" [title]="clearLabel()"
        (mousedown)="$event.preventDefault()" (click)="wipe()"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true" focusable="false"><path d="M18 6 6 18M6 6l12 12" /></svg></button>
    } @else {
      <svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="m6 9 6 6 6-6" /></svg>
    }<ng-content />
    @if (listed()) {
      <ul [id]="id + '-list'" class="kit-listbox" role="listbox" [attr.aria-label]="listLabel() ?? label()">
        @for (o of found(); track $index; let i = $index) {
          <li
            role="option"
            [id]="id + '-o' + i"
            [attr.aria-selected]="active() === i"
            [class.is-active]="active() === i"
            (mousedown)="$event.preventDefault()"
            (click)="pick(o)"
            (mouseenter)="active.set(i)"
          >
            @if (option(); as opt) {
              <ng-container *ngTemplateOutlet="opt.template; context: { $implicit: o }" />
            } @else {
              {{ textOf()(o) }}
            }
          </li>
        }
        @if (footer(); as f) {
          <li
            role="option"
            class="kit-listbox-footer"
            [id]="id + '-o' + found().length"
            [attr.aria-selected]="active() === found().length"
            [class.is-active]="active() === found().length"
            (mousedown)="$event.preventDefault()"
            (click)="pickFooter()"
            (mouseenter)="active.set(found().length)"
          >{{ f }}</li>
        }
        @if (error(); as e) {
          <li role="alert" class="kit-listbox-error">{{ e }}</li>
        } @else {
          @if (!found().length && !searching() && noMatch(); as none) {
            <li role="presentation" class="kit-listbox-empty">{{ none }}</li>
          }
        }
      </ul>
    }`,
  styles: `
    :host { display: block; position: relative; }
    /* The clear control sits inside the field's right end while the field holds a value (the reserved slot idea of ui.md 4.4.6). */
    .clear { position: absolute; top: 50%; right: var(--space-2); transform: translateY(-50%); display: inline-flex; align-items: center; justify-content: center; width: 1.25rem; height: 1.25rem; padding: 0; border: 0; background: none; color: var(--color-text-muted); cursor: pointer; border-radius: var(--radius-s); }
    .clear:hover { color: var(--color-text); }
    .clear:focus-visible { outline: none; box-shadow: var(--focus-ring); }
    .clear svg { width: 1rem; height: 1rem; }
    /* The chevron of an empty field: the clear control's box and place, so that the one replaces the other. */
    .chev { position: absolute; top: 50%; right: var(--space-2); transform: translateY(-50%); box-sizing: border-box; width: 1.25rem; height: 1.25rem; padding: 0.125rem; color: var(--color-text-muted); pointer-events: none; }
    input { padding-right: 2.25rem; }
  `,
})
export class Combobox<T> {
  /** The field's name; also the list's name, unless `listLabel` is given. */
  readonly label = input.required<string>();
  readonly listLabel = input<string | null>(null);
  readonly placeholder = input('');
  /** The search: the text in, the matches out. Its promise rejects on a failed request. */
  readonly lookUp = input.required<(q: string) => Promise<readonly T[]>>();
  /** The text of a match, for a match drawn without a kitComboboxOption template. */
  readonly textOf = input<(o: T) => string>((o) => String(o));
  /** The shortest text that is searched; a shorter one closes the list. */
  readonly minLength = input(1);
  /** The last row, when given: a row of its own, picked with the arrows and Enter like a match. */
  readonly footer = input<string | null>(null);
  /** The line shown when the search finds nothing. Null: no line. */
  readonly noMatch = input<string | null>(null);
  /** The line shown when the search fails, from the error. */
  readonly errorText = input<(e: unknown) => string>(() => '');
  /** The label of the clear control, shown while the field holds a text. Empty: no clear control. */
  readonly clearLabel = input('');
  /** The clear control was used: the field is empty and its matches forgotten. The caller drops the selection it made. */
  readonly cleared = output<void>();
  /** The text of the field. Two-way: the caller can read it and set it. */
  readonly query = model('');
  /** A match was picked (click or Enter on the active row). The text becomes the match's text. */
  readonly picked = output<T>();
  /** The footer row was picked. */
  readonly footerPicked = output<void>();
  /** Enter with no active row: the trimmed text, if it is at least `minLength` long. */
  readonly submitted = output<string>();

  protected readonly id = `kit-combobox-${++nextId}`;
  protected readonly option = contentChild(ComboboxOption);
  private readonly field = viewChild.required<ElementRef<HTMLInputElement>>('input');
  protected readonly open = signal(false);
  protected readonly active = signal(0);
  protected readonly searching = signal(false);
  protected readonly found = signal<readonly T[]>([]);
  protected readonly error = signal('');
  /** Rows the arrows can reach: the matches, then the footer. */
  protected readonly count = computed(() => this.found().length + (this.footer() ? 1 : 0));
  /** The list is drawn: open, and with a row, a line or an error to show (no empty box while a search runs). */
  protected readonly listed = computed(
    () => this.open() && (this.count() > 0 || !!this.error() || (!this.searching() && !!this.noMatch())),
  );
  /** The text the matches in `found` belong to; null before any search, so that a first click on an empty field lists them. */
  private loaded: string | null = null;
  private timer?: ReturnType<typeof setTimeout>;
  /** Counts the searches; an answer to an older one is dropped. */
  private seq = 0;

  constructor() {
    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  /** Moves the focus to the field. */
  focus(): void {
    this.field().nativeElement.focus();
  }

  /** Closes the list. The text stays. */
  close(): void {
    clearTimeout(this.timer);
    this.searching.set(false);
    this.open.set(false);
    this.active.set(0);
  }

  /** The clear control: empties the field, then tells the caller. */
  protected wipe(): void {
    this.clear();
    this.field().nativeElement.focus();
    this.cleared.emit();
  }

  /** Empties the field and forgets its matches. */
  clear(): void {
    this.close();
    this.seq++;
    this.query.set('');
    this.found.set([]);
    this.error.set('');
    this.loaded = null;
  }

  protected type(q: string): void {
    this.query.set(q);
    this.active.set(0);
    this.error.set('');
    this.seq++;
    clearTimeout(this.timer);
    if (q.trim().length < this.minLength()) {
      this.found.set([]);
      this.searching.set(false);
      this.open.set(false);
      return;
    }
    this.open.set(true);
    this.searching.set(true);
    this.timer = setTimeout(() => this.run(q), PAUSE);
  }

  /** Opens the list (a click); the search runs again only when the text changed since the last answer. */
  protected show(): void {
    if (this.open() || this.query().trim().length < this.minLength()) return;
    this.open.set(true);
    if (this.loaded !== this.query()) this.run(this.query());
  }

  private run(q: string): void {
    clearTimeout(this.timer);
    const n = ++this.seq;
    this.loaded = q;
    this.searching.set(true);
    this.lookUp()(q.trim()).then(
      (items) => {
        if (n !== this.seq) return;
        this.found.set(items);
        this.error.set('');
        this.searching.set(false);
      },
      (err: unknown) => {
        if (n !== this.seq) return;
        this.found.set([]);
        this.error.set(this.errorText()(err));
        this.searching.set(false);
      },
    );
  }

  protected key(e: KeyboardEvent): void {
    const n = this.count();
    const open = this.open();
    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        if (!open) {
          this.show();
          this.active.set(0);
        } else if (n) {
          this.active.set((this.active() + 1) % n);
        }
        return;
      case 'ArrowUp':
        e.preventDefault();
        if (!open) {
          this.show();
          this.active.set(Math.max(0, this.count() - 1));
        } else if (n) {
          this.active.set((this.active() - 1 + n) % n);
        }
        return;
      case 'Home':
        if (open && n) {
          e.preventDefault();
          this.active.set(0);
        }
        return;
      case 'End':
        if (open && n) {
          e.preventDefault();
          this.active.set(n - 1);
        }
        return;
      case 'Enter': {
        e.preventDefault();
        if (open && this.active() < n) {
          this.choose(this.active());
          return;
        }
        const text = this.query().trim();
        if (text.length >= this.minLength()) this.submitted.emit(text);
        return;
      }
      case 'Escape':
        if (open) {
          e.preventDefault();
          this.close();
        } else if (this.query()) {
          e.preventDefault();
          this.clear();
        }
        return;
      case 'Tab':
        this.close();
        return;
    }
  }

  /** The row at `i`: a match, or the footer after the matches. */
  private choose(i: number): void {
    const items = this.found();
    if (i < items.length) this.pick(items[i]);
    else this.pickFooter();
  }

  protected pick(o: T): void {
    this.query.set(this.textOf()(o));
    this.close();
    this.picked.emit(o);
  }

  protected pickFooter(): void {
    this.close();
    this.footerPicked.emit();
  }
}
