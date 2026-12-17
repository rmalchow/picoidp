import { ChangeDetectionStrategy, Component, type ElementRef, effect, input, model, viewChildren } from '@angular/core';

const LENGTH = 6;

/**
 * <kit-digits [(value)]="code" inputId="enrol-code" label="Code from your authenticator app" />: an authenticator code as six
 * boxes of one digit, as on the sign-in pages (backend/internal/web/static/digits.js, totp-boxes design.md), so
 * that it reads apart from the mail code's two boxes of four. A digit moves on, Backspace clears and moves back,
 * the arrow keys move; a paste or an autofill spreads the digits (a whole code from the first box); anything but
 * digits is dropped. `inputId` goes to the first box, for a <label for>; `label` names the group; `hint` gives each
 * box its faint digit. Setting value from outside (to '' after a submit) fills the boxes anew.
 */
@Component({
  selector: 'kit-digits',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="digits" role="group" [attr.aria-label]="label()">
      @for (i of places; track i) {
        <input #box class="code" inputmode="numeric" [attr.id]="i === 0 ? inputId() || null : null"
          [attr.autocomplete]="i === 0 ? 'one-time-code' : 'off'" [attr.aria-label]="boxLabel()(i + 1, places.length)"
          [placeholder]="hint().charAt(i)" [required]="required()"
          (focus)="box.select()" (input)="typed(i, box)" (keydown)="key($event, i)" (paste)="pasted($event, i)" />
      }
    </span>
  `,
  styles: `
    :host { display: block; }
    .digits { display: flex; gap: var(--space-2); }
    input.code {
      flex: 1 1 0; min-width: 0; height: 3.25rem; padding: 0; text-align: center;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 1.5rem;
    }
    input.code::placeholder { color: var(--color-text-muted); opacity: 1; }
  `,
})
export class Digits {
  readonly value = model('');
  readonly inputId = input('');
  /** The group's name, the accessible name of the group of boxes. */
  readonly label = input.required<string>();
  /** The accessible name of one box from its number (from 1) and the box count; the app words it. */
  readonly boxLabel = input.required<(i: number, total: number) => string>();
  readonly hint = input('123456');
  readonly required = input(false);
  protected readonly places = Array.from({ length: LENGTH }, (_, i) => i);
  private readonly boxes = viewChildren<ElementRef<HTMLInputElement>>('box');

  constructor() {
    // A value set from outside fills the boxes; one the boxes made is theirs already.
    effect(() => {
      const v = this.value();
      const boxes = this.inputs();
      if (boxes.length && v !== this.joined(boxes)) {
        boxes.forEach((b, i) => (b.value = v.charAt(i)));
      }
    });
  }

  protected typed(i: number, box: HTMLInputElement): void {
    const digits = box.value.replace(/\D/g, '');
    if (digits.length <= 1) {
      box.value = digits;
      this.sync();
      if (digits && i < LENGTH - 1) this.focus(i + 1);
      return;
    }
    // Several digits at once: an autofill, or a paste the browser did not report as one.
    box.value = '';
    this.fill(digits.length >= LENGTH ? 0 : i, digits);
  }

  protected key(e: KeyboardEvent, i: number): void {
    const boxes = this.inputs();
    if (/^\d$/.test(e.key) && !e.ctrlKey && !e.metaKey && !e.altKey) {
      boxes[i].value = ''; // a digit typed into a filled box replaces it, wherever the caret was
    } else if (e.key === 'Backspace' && !boxes[i].value && i > 0) {
      e.preventDefault();
      boxes[i - 1].value = '';
      this.sync();
      this.focus(i - 1);
    } else if (e.key === 'ArrowLeft' && i > 0) {
      e.preventDefault();
      this.focus(i - 1);
    } else if (e.key === 'ArrowRight' && i < LENGTH - 1) {
      e.preventDefault();
      this.focus(i + 1);
    }
  }

  protected pasted(e: ClipboardEvent, i: number): void {
    const digits = (e.clipboardData?.getData('text') ?? '').replace(/\D/g, '');
    e.preventDefault();
    if (digits) this.fill(digits.length >= LENGTH ? 0 : i, digits);
  }

  private fill(i: number, digits: string): void {
    const boxes = this.inputs();
    for (let k = 0; k < digits.length && i + k < LENGTH; k++) boxes[i + k].value = digits.charAt(k);
    this.sync();
    this.focus(i + digits.length);
  }

  private focus(i: number): void {
    this.inputs()[Math.max(0, Math.min(i, LENGTH - 1))]?.focus();
  }

  private sync(): void {
    this.value.set(this.joined(this.inputs()));
  }

  private inputs(): HTMLInputElement[] {
    return this.boxes().map((b) => b.nativeElement);
  }

  private joined(boxes: HTMLInputElement[]): string {
    return boxes.map((b) => b.value).join('');
  }
}
