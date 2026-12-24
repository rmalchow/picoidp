import { ChangeDetectionStrategy, Component, output, signal, computed } from '@angular/core';
import { LOGOS } from '../app-logos/catalogue';
import { t } from '../i18n/messages';

/** The logo's raster size, the size of an uploaded icon (256 × 256). */
const SIZE = 256;

/** Rasterises a catalogue logo (served from logos/, see angular.json) to a 256 px PNG the editor can upload. */
async function logoAsPng(name: string): Promise<File> {
  const img = new Image();
  img.src = `logos/${name}.svg`;
  await img.decode();
  const canvas = document.createElement('canvas');
  canvas.width = SIZE;
  canvas.height = SIZE;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('no canvas');
  ctx.drawImage(img, 0, 0, SIZE, SIZE);
  const blob = await new Promise<Blob>((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('no png'))), 'image/png'),
  );
  return new File([blob], `${name}.png`, { type: 'image/png' });
}

/**
 * Picks an application logo from the catalogue (the 251 logos under app-logos/). A pick is rasterised to a PNG and
 * emitted; the card then uploads it on Save, the same as a dropped image.
 */
@Component({
  selector: 'idp-logo-picker',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="logo-picker">
      <label class="kit-label" for="logo-search">{{ t('admin.logo_picker.search') }}</label>
      <input id="logo-search" type="search" [value]="query()" (input)="query.set($any($event.target).value)" />
      @if (error()) { <p class="kit-field-error" role="alert">{{ t('admin.logo_picker.failed') }}</p> }
      <ul class="logo-grid" [attr.aria-label]="t('admin.logo_picker.label')">
        @for (logo of shown(); track logo.name) {
          <li>
            <button type="button" class="logo-cell" [attr.aria-label]="t('admin.logo_picker.choose', { title: logo.title })" [title]="logo.title"
              (click)="pick(logo.name)">
              <img [src]="'logos/' + logo.name + '.svg'" alt="" width="40" height="40" loading="lazy" />
            </button>
          </li>
        } @empty {
          <li class="kit-note">{{ t('admin.logo_picker.none') }}</li>
        }
      </ul>
    </div>
  `,
  styles: `
    .logo-grid { list-style: none; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(3rem, 1fr)); gap: var(--space-2); max-height: 18rem; overflow: auto; }
    .logo-cell { width: 100%; padding: var(--space-2); background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius-m); }
    .logo-cell img { display: block; margin: 0 auto; width: 2.5rem; height: 2.5rem; }
  `,
})
export class LogoPicker {
  protected readonly t = t;
  /** The chosen logo, rasterised, as a PNG file. */
  readonly picked = output<File>();

  protected readonly query = signal('');
  protected readonly error = signal(false);
  protected readonly shown = computed(() => {
    const q = this.query().trim().toLowerCase();
    return q ? LOGOS.filter((l) => l.title.toLowerCase().includes(q) || l.name.includes(q)) : LOGOS;
  });

  protected async pick(name: string): Promise<void> {
    this.error.set(false);
    try {
      this.picked.emit(await logoAsPng(name));
    } catch {
      this.error.set(true);
    }
  }
}
