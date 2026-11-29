# Site: fixed animated background (experiment)

The night sky and landscape now sit in one fixed layer behind the whole home page. The page scrolls over it. Docs and privacy pages are untouched.

## Files

- `site/src/app/page.tsx`: `FIXED_BACKGROUND` constant. When true, the hero renders `<Space fixed />` (no sticky box, no negative margin). Section wrappers get `fx-section`, the "Real usage" section gets `fx-subtle`, and headings and copy get `fx-copy`. No copy text changed.
- `site/src/app/space.tsx`: `Space` takes `fixed`. Fixed means `position: fixed; inset: 0; z-index: -10; pointer-events: none`. A phone-width screen (under 640px) in fixed mode draws half the stars, no shooting stars and at 1x pixel ratio.
- `site/src/app/scroll-story.tsx`: added `fx-copy` to its heading, label and step list.
- `site/src/app/globals.css`: the `--bg-scrim` variable and the `fx-*` rules, all keyed on `[data-fixed-bg]`.

## Tuning: `--bg-scrim`

In `site/src/app/globals.css`, `:root { --bg-scrim: 0.1; }`.

- Range 0 to 1. This is how much of the page color covers the sky behind whole sections.
- 0 shows the sky fully. 1 is solid, like before. Good range: 0 to 0.35.
- It also feeds the other layers: scroll-stack cards use scrim + 0.6, and copy blocks use scrim + 0.4 with a soft edge and a text shadow. So text stays readable even at 0.
- The terminal windows (`bg-code-bg`) stay solid black on purpose: they are content.

## Switch back to hero-only

In `site/src/app/page.tsx`, set `const FIXED_BACKGROUND = false;`. That restores the old sticky hero sky. The CSS has no effect without the fixed layer.

## Behavior

- Reduced motion: one still frame, no animation.
- Hidden tab: the animation loop stops (visibilitychange).
- Only a canvas is redrawn each frame. No blur filters over the moving layer.

## Trade-offs

- Readability: stars and mountains sit behind text. The soft scrims and text shadows handle it. At a scrim of 0.1 the contrast of body text is held up by the copy scrim, not the section. Copy scrim areas show as faint dark halos if you look for them.
- Battery: the canvas now animates for the whole scroll, not only in the hero. It is one 2D canvas, but it is always on screen. Phones get the lighter version.
- The mountains are always at the bottom of the screen, so they sit behind whatever is there, including the cards. Cards are mostly opaque, so this is fine, but small text near the bottom edge sees the hills.
- The cookie banner and header are unchanged.

## Checked

`npm.cmd run lint` and `npm.cmd run build` pass. A headless Edge screenshot of the top of the page shows the sky and hills. Scrolled views were not checked in a real browser: please scroll `http://localhost:3000` and tune `--bg-scrim`.
