# Drawings: sources

These are the SVG sources of the drawings in the documentation. The website does not use them: it shows the
WebP pictures in `docs/public/images/`, which are made from these files, so that a page shows a picture rather
than a file that can carry programs. This folder is not built and not checked.

To change a drawing:

1. Edit the SVG here (its text is in the drawing; `font-family` as in the other drawings).
2. Export it to PNG at 1280 pixels wide, with a transparent background:

   ```sh
   inkscape <name>.svg --export-type=png --export-width=1280 --export-filename=<name>.png
   ```

3. Make the WebP picture, the same name, in `docs/public/images/`:

   ```sh
   cwebp -q 90 <name>.png -o ../users/images/<name>.webp
   ```

4. Check the picture in `docs/site/shots.json` (its `shows` text) and the page's description of it.

A drawing is drawn in the light palette. The website turns it over in dark mode, so a white background would
turn black there; keep the background transparent.
