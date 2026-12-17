# The reference page's screenshot check (development/reference-shots/shots.py, `development/dev ui-check`).
# Playwright's Python image carries Chromium; the Playwright package of the same version is added on top, since
# the image does not ship it. Bump both tags together, and IDP_REFERENCE_SHOTS_IMAGE in development/dev.
FROM mcr.microsoft.com/playwright/python:v1.66.0-noble
RUN pip install --no-cache-dir --break-system-packages playwright==1.66.0
