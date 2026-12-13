/**
 * The application logo catalogue (logo-catalogue-frontend design Decisions 1, 3): loaded as a lazy
 * chunk when a Logo card's choice opens; a picked logo is drawn as a PNG and uploaded.
 */

/** One logo of the catalogue, its image a data URL cut from the sprite. */
export interface CatalogueLogo {
  readonly name: string;
  readonly title: string;
  readonly svg: string;
  readonly src: string;
}

/** The size of the PNG a picked logo is uploaded as. */
export const PICK_SIZE = 256;

/** Cuts every `<symbol>` of the sprite into a standalone SVG, keyed by its id. */
export function symbols(sprite: string, size = PICK_SIZE): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of sprite.matchAll(/<symbol id="([^"]+)" viewBox="([^"]+)">(.*?)<\/symbol>/g)) {
    out.set(m[1], `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${m[2]}" width="${size}" height="${size}">${m[3]}</svg>`);
  }
  return out;
}

export const dataUrl = (svg: string): string => 'data:image/svg+xml,' + encodeURIComponent(svg);

/** The catalogue, by title; loading it fetches its chunk once. */
export async function loadCatalogue(): Promise<readonly CatalogueLogo[]> {
  const { LOGOS, SPRITE } = await import('./app-logos/catalogue');
  const svgs = symbols(SPRITE);
  return LOGOS.flatMap((l) => {
    const svg = svgs.get(l.name);
    return svg ? [{ ...l, svg, src: dataUrl(svg) }] : [];
  });
}

/** Draws svg as a PICK_SIZE × PICK_SIZE PNG. */
export async function pngOf(svg: string): Promise<Blob> {
  const img = new Image(PICK_SIZE, PICK_SIZE);
  img.src = dataUrl(svg);
  await img.decode();
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = PICK_SIZE;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('no canvas');
  ctx.drawImage(img, 0, 0, PICK_SIZE, PICK_SIZE);
  return new Promise((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('no PNG'))), 'image/png'),
  );
}
