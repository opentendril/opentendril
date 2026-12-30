# Greenhouse vNext visual evidence

These captures come from the packaged Vite build exercised by the Playwright
suite. The HTTP and EventBus observations are disposable fixtures; displayed
records are illustrative and are not runtime or production observations.

## Home

![Home page](home-page.png)

## Work

![Work page](work-page.png)

## Fruit

![Fruit page](fruit-page.png)

## Workspaces

![Workspaces page](workspaces-page.png)

## Lifecycle confirmation

![Fruit lifecycle confirmation](lifecycle-confirmation.png)

## Stale evidence

![Stale evidence remains identified](stale-evidence.png)

## Narrow viewport

![Greenhouse at a narrow viewport](narrow-viewport.png)

## Navigation observation

The accompanying [request timing record](lifecycle-navigation-metrics.json)
shows one `GET /v1/lifecycle` in 36 ms, no separate Fruit inventory read, and
one EventBus connection across Home → Work → Fruit → Workspaces → Home → Work.
This is a Playwright fixture timing sample, not a real-Stem measurement.
