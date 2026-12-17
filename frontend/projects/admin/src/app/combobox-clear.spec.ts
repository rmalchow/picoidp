import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Combobox } from '@idp/shared';

// The clear control sits in the field's chevron place while the field holds a text (filter-clear-in-field).
@Component({
  selector: 'idp-clear-host',
  imports: [Combobox],
  template: `<kit-combobox label="Who" clearLabel="Clear filter" [minLength]="0" [lookUp]="lookUp" [(query)]="q" />`,
})
class ClearHost {
  readonly q = signal('');
  readonly lookUp = () => Promise.resolve([]);
}

describe('Combobox clear control', () => {
  it('an empty field shows the chevron and no clear control', () => {
    const fixture = TestBed.createComponent(ClearHost);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('.chev')).not.toBeNull();
    expect(el.querySelector('button.clear')).toBeNull();
  });

  it('a field with a text shows the clear control in place of the chevron, named by the caller', () => {
    const fixture = TestBed.createComponent(ClearHost);
    fixture.componentInstance.q.set('al');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('.chev')).toBeNull();
    expect(el.querySelector('button.clear')!.getAttribute('aria-label')).toBe('Clear filter');
  });

  it('clicking the clear control empties the field and returns the focus to it', () => {
    const fixture = TestBed.createComponent(ClearHost);
    fixture.componentInstance.q.set('al');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    (el.querySelector('button.clear') as HTMLButtonElement).click();
    fixture.detectChanges();
    const input = el.querySelector('input') as HTMLInputElement;
    expect(fixture.componentInstance.q()).toBe('');
    expect(input.value).toBe('');
    expect(document.activeElement).toBe(input);
    expect(el.querySelector('.chev')).not.toBeNull();
  });
});
