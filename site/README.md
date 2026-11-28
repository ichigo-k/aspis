# Aspis website

The landing page for Aspis: what it does, how to install `asp` and `aspd`, and how to set up a server. Next.js (App Router) and Tailwind CSS.

## Run it

```
cd site
npm install
npm run dev
```

Open http://localhost:3000.

On Windows PowerShell, if `npm` says "running scripts is disabled", use `npm.cmd` instead of `npm`.

## Check it

```
npm run lint
npm run build
```

## Files

- `src/app/page.tsx`: the page.
- `src/app/install-tabs.tsx`: the macOS/Linux and Windows install switch.
- `src/app/copy-button.tsx`: the copy button and command line box.
- `src/app/globals.css`: colors and fonts (theme "Signal").
- `go.mod`: keeps this folder out of the Go module, so `go vet ./...` skips `node_modules`.

Install commands point at `ichigo-k/aspis-releases`. Change `BASE` in `page.tsx` and `install-tabs.tsx` if that moves.
