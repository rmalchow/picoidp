import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { Icon } from './icon';
import { menuKey } from './menu-keys';

/** One offered language: its tag and its name in itself. */
export interface LangOption {
  tag: string;
  name: string;
}

/**
 * <kit-lang-menu [languages]="…" [current]="tag" [buttonLabel]="…" [menuLabel]="…" (choose)="…" />: the language menu of
 * the top bar. The current language in its own name opens every offered language, each in its own name, the current one
 * ticked. Choosing emits the tag; saving it is the app's business. Its words (the labels) come from the app.
 */
@Component({
  selector: 'kit-lang-menu',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:pointerdown)': 'outside($event)' },
  template: `
    <button
      #button
      type="button"
      class="cur"
      aria-haspopup="menu"
      [attr.aria-expanded]="open()"
      [attr.aria-label]="buttonLabel()"
      (click)="toggle()"
      (keydown)="buttonKey($event)"
    >
      <kit-icon name="languages" />
      <span class="name" [attr.lang]="current().tag">{{ current().name }}</span>
      <kit-icon class="caret" name="chevron-down" />
    </button>
    @if (open()) {
      <div #menu class="kit-menu" role="menu" [attr.aria-label]="menuLabel()" (keydown)="menuKeys($event)">
        @for (l of languages(); track l.tag) {
          <button type="button" role="menuitemradio" [attr.aria-checked]="l.tag === current().tag" [attr.lang]="l.tag" (click)="pick(l.tag)">
            {{ l.name }}
            @if (l.tag === current().tag) { <kit-icon class="tick" name="check" /> }
          </button>
        }
      </div>
    }
  `,
  styles: `
    :host { position: relative; display: inline-flex; }
    .cur {
      gap: var(--space-2); padding: 0 var(--space-2); min-height: 2.25rem;
      border-color: transparent; background: transparent; border-radius: var(--radius-pill);
      color: var(--color-text-muted); font-weight: 500;
    }
    .cur:hover, .cur[aria-expanded='true'] { background: var(--color-surface-hover); color: var(--color-text); }
    .caret { width: 0.9em; height: 0.9em; }
    .tick { margin-inline-start: auto; color: var(--color-link); }
    @media (max-width: 48rem) { .caret { display: none; } }
  `,
})
export class LangMenu {
  /** The offered languages, in the order they are listed. */
  readonly languages = input.required<readonly LangOption[]>();
  /** The current language's tag; an unknown tag shows the first language. */
  readonly current_ = input.required<string>({ alias: 'current' });
  /** The button's accessible name, from the app's words. */
  readonly buttonLabel = input('');
  /** The menu's accessible name, from the app's words. */
  readonly menuLabel = input('');
  /** The tag the reader chose. */
  readonly choose = output<string>();
  protected readonly current = computed(() => this.languages().find((l) => l.tag === this.current_()) ?? this.languages()[0]);
  protected readonly open = signal(false);
  private readonly button = viewChild.required<ElementRef<HTMLButtonElement>>('button');
  private readonly menu = viewChild<ElementRef<HTMLElement>>('menu');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  protected pick(tag: string): void {
    this.close(true);
    this.choose.emit(tag);
  }

  protected toggle(): void {
    if (this.open()) this.close(false);
    else this.show(false);
  }

  private show(focusCurrent: boolean): void {
    this.open.set(true);
    if (focusCurrent) {
      afterNextRender(() => (this.items().find((b) => b.getAttribute('aria-checked') === 'true') ?? this.items()[0])?.focus(), {
        injector: this.injector,
      });
    }
  }

  private close(refocus: boolean): void {
    if (!this.open()) return;
    this.open.set(false);
    if (refocus) this.button().nativeElement.focus();
  }

  private items(): HTMLElement[] {
    return [...(this.menu()?.nativeElement.querySelectorAll<HTMLElement>('[role=menuitemradio]') ?? [])];
  }

  protected buttonKey(e: KeyboardEvent): void {
    if (e.key === 'ArrowDown' || ((e.key === 'Enter' || e.key === ' ') && !this.open())) {
      e.preventDefault();
      this.show(true);
    } else if (e.key === 'Escape') {
      this.close(true);
    }
  }

  protected menuKeys(e: KeyboardEvent): void {
    menuKey(e, this.items(), () => this.close(true));
  }

  protected outside(e: Event): void {
    if (this.open() && !this.host.contains(e.target as Node)) this.close(false);
  }
}
