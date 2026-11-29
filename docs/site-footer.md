# Site footer

## What changed

The footer is now a full footer instead of one row:

- Brand block: the `Logo` wordmark (from `site-header.tsx`), a one-line tagline, the one-line install command with the existing `CopyButton`, and a link to the Windows install guide.
- Four link columns: Product, Docs, Project, Legal. "Cookie settings" sits under Legal.
- Bottom bar: copyright and the version (`VERSION` from `links.ts`).
- Over the home page's fixed sky, the footer has its own near-solid background (`bg-bg/95`), so it stays readable. It does not use `--bg-scrim`.
- Focus: links use the site's global `:focus-visible` outline. The text also brightens on focus.
- Motion: only a 150 ms color change. Nothing moves, so reduced motion needs no special case.
- External links (GitHub, Releases) use `target="_blank" rel="noopener noreferrer"` and have hidden "opens in a new tab" text for screen readers.

## Files

- `site/src/app/site-footer.tsx`: rewritten.
- `site/src/app/links.ts`: added `REPO` (the aspis-releases GitHub repo).

`globals.css` and `layout.tsx` were not touched. No new dependencies.

## How to edit links

Edit the `columns` list at the top of `site-footer.tsx`. Each link is `{ label, href }`. Add `ext: true` for a link that leaves the site. Repo and release URLs live in `links.ts`. Internal hrefs match `docs/nav.ts` and `/privacy`.

The year is fixed in `YEAR` because Next.js 16 refuses `new Date()` in a prerendered page. Change it each year.

## Checked

- `npm.cmd run lint`: passes.
- `npm.cmd run build`: passes (all routes prerender).
- Edge headless screenshots of `/privacy` at 1280 wide: footer renders in four columns with the bottom bar. At the phone-size shot, the footer stacks and the install line scrolls sideways inside its box.

## Not checked

- Edge headless will not go below about 500 px wide, so a true 320 px layout was not seen. The grid uses `min-w-0` and two columns on phones to avoid overflow.
- `/docs` pages: screenshots were taken but not looked at one by one. The footer is in the root layout, so it is the same component.
- The home page footer over the moving sky was not scrolled to in a real browser.
- Keyboard focus and the copy button were not tried by hand.
- The cookie banner covers the footer's left side until a choice is made.
- The Windows install command is not in the footer, only a link to the install guide.
- The `/docs/*` and `/privacy` hrefs were read from `nav.ts`, not clicked.
