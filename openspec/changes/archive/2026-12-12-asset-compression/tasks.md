## 1. Sign-in static files

- [x] 1.1 `web.revalidated`: ETag, `no-cache`, gzip when accepted, made once; `fonts.css` and the stylesheet and scripts under `/static/` use it
- [x] 1.2 Test: 304 on `If-None-Match`, gzip, `gzip;q=0`

## 2. Apps

- [x] 2.1 `spa.serveFile`: `.js` and `.css` gzip-compressed when accepted, cached per app after the first request; `AcceptsGzip` and `Gzip` move to `spa`
- [x] 2.2 Test: gzip with unchanged cache headers, `gzip;q=0`, other files untouched
- [x] 2.3 Spec: Profile app responses
