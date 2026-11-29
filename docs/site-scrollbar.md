# Site scrollbar

## What changed
One rule set in `site/src/app/globals.css` styles every scrollbar on the site: the page, the install box, usage tabs, docs code blocks, docs tables, and the docs sidebar and table of contents.

- Slim (8px), transparent track, rounded thumb, no arrow buttons.
- The thumb sits inside a 2px transparent border, so it floats off the edge and does not touch the text.
- Thumb color is `--scroll-thumb` (already in the theme). Hover color is `--scroll-thumb-hover`, which is `--muted`.
- Chrome and Edge use the `::-webkit-scrollbar` rules. Firefox uses `scrollbar-width: thin` and `scrollbar-color`, inside an `@supports not selector(::-webkit-scrollbar)` block.

Why the standard properties are not set for everyone: current Chrome and Edge ignore all `::-webkit-scrollbar` rules once `scrollbar-color` is set, and then you lose the rounded thumb and spacing.

The Copy button sits in the tab header row above the code, so it never overlaps the scroll area. No component files were changed.

## Files
- `site/src/app/globals.css` (replaced the old `pre` scrollbar rule and the `.side-scroll` rules).

`.side-scroll` is still used in the docs markup and now has no special rule. It matches the global one.

## Tune
In `:root` in `globals.css`:

| Variable | Meaning | Now |
| --- | --- | --- |
| `--scroll-size` | bar thickness | `8px` |
| `--scroll-thumb` | thumb color | `#3a3a42` |
| `--scroll-thumb-hover` | thumb color on hover | `var(--muted)` |

The visible thumb is the size minus 4px (the 2px border on each side). Change `border: 2px` in `*::-webkit-scrollbar-thumb` for more or less spacing.

## Checked
`npm.cmd run lint` and `npm.cmd run build` pass in `site\`. A headless Edge screenshot of the home page shows the slim dark page scrollbar. The install box is below the fold and was not captured, so check it in a live browser.
