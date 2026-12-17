import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Combobox } from '@idp/shared';

// Focus opens a combobox and runs its search, when the text meets the minimum length (focus-opens-combobox).
@Component({
  selector: 'idp-test-host',
  imports: [Combobox],
  template: `<kit-combobox label="Who" [minLength]="min()" [lookUp]="lookUp" />`,
})
class Host {
  readonly min = signal(0);
  readonly lookUp = (q: string) => (calls.push(q), Promise.resolve(['alice']));
}

let calls: string[] = [];

function field(host: HTMLElement): HTMLInputElement {
  return host.querySelector('input')!;
}

describe('Combobox focus', () => {
  beforeEach(() => {
    calls = [];
  });

  it('a field with minimum 0 searches once on focus, for its empty text, and opens the list', async () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    field(el).dispatchEvent(new Event('focus'));
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(calls).toEqual(['']);
    expect(field(el).getAttribute('aria-expanded')).toBe('true');
  });

  it('a field below its minimum length stays closed on focus and runs no search', async () => {
    const fixture = TestBed.createComponent(Host);
    fixture.componentRef.instance.min.set(2);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    field(el).dispatchEvent(new Event('focus'));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(calls).toEqual([]);
    expect(field(el).getAttribute('aria-expanded')).not.toBe('true');
  });
});
