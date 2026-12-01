# AGENTS.md

Rules for every AI agent working in this repository.

<!-- setup:project -->
## Project
- **Name**: Money 24 (`money24`)
- **What it is**: Landing page for Money 24 by DOGS, created from the DOGS Svelte template.
- Keep `start.js` and `addons/` working whenever the template changes. A generated app must be ready to install and run.
- **Main tech stack**: Vite, Svelte 5, Tailwind CSS v4, JavaScript with JSDoc, Cloudflare Workers, D1, R2, Pages, optional Tauri 2 native shells, and a Go trading engine in `engine/`. No ORM.
<!-- /setup:project -->

## Cloudflare environments
- **For now, Money 24 keeps its data off Cloudflare.** Only minimal D1 records, the static Pages site and the desk's Tunnel and Worker touch it. No R2, no news, no backups, no cloud machine. Everything else stays on the owner's PC, and the account stays on the free plan.
- Use Cloudflare Workers and D1 for serverless logic and relational data, with R2 for object storage when needed. Use Cloudflare bindings and D1 APIs directly. Stay inside the free tier, cache responses, lazy load, and keep data locally so each visitor makes as few requests as possible.
- Server code lives in `api/`: Pages Functions in `api/functions/`, SQL migrations in `api/migrations/`, Wrangler config in `api/wrangler.jsonc`. The optional Tauri shell lives in `src/tauri/`. The Go trading engine lives in `engine/`; its local SQLite migrations live in `engine/migrations/` as versioned SQL, embedded in the binary.
- Database changes require versioned SQL migrations. SQL migrations are the source of truth; do not duplicate database schemas in application code.
- All apps use three isolated environments:
  - **Local**: `npx wrangler pages dev ../dist`, run from `api/`, runs Pages Functions on Workers locally with Miniflare. D1 uses a local SQLite database under `api/.wrangler/state/`; this data is machine-local and must never be committed or connected to production. Standalone Workers use `npx wrangler dev`.
  - **Staging / Preview**: Cloudflare Pages preview deployments run on Cloudflare's edge and share a dedicated staging D1 database populated only with synthetic test data. GitHub Actions deploys branch pushes and same-repository pull requests here. Fork pull requests cannot access deployment secrets and are not deployed.
  - **Production**: Cloudflare Pages and Workers run on Cloudflare's edge for live users and use the production D1 database. GitHub Actions deploys production only from `master`.
- Never point local or staging at the production D1 database. Keep staging and production bindings separate in Cloudflare configuration.
- All branch previews share staging D1. Keep migrations additive and backward compatible, use unique timestamped migration names, and never reset or destructively seed the shared staging database from a preview.
- Native apps call the same Cloudflare APIs as the web app. Never connect a client app directly to D1 or embed Cloudflare credentials in browser code, Vite `VITE_*` variables, or native bundles.
- Authenticate and authorize every protected Worker route, validate input on the server, and bound query sizes. Cache public reads and rate-limit expensive or write operations to protect Cloudflare quotas.
- Test CORS from each shipped Tauri WebView origin. Allow only the app's web and native origins; do not use wildcard origins for credentialed requests.
- Store secrets in Cloudflare Worker secrets or GitHub Actions secrets, use least-privilege API tokens, and never commit credentials. Preview builds must not receive production secrets.
- SQL migration files are the only database schema source. Apply them to local D1 while developing and to staging before production. Test migrations against staging before promoting them. Destructive production migrations require a tested recovery plan and explicit backup plan.
- Keep dependencies current at stable releases when changing them. Prefer small, maintained packages and avoid unnecessary dependencies.
- Website and Pages Functions deployments use GitHub Actions: every branch and same-repository pull request goes to preview; only `master` goes to production. Test preview deployments before merging.
- Native release artifacts use the manually triggered GitHub Actions workflow. The generated app may target any selection of Web, Android, iOS, macOS, Windows, and Linux. Keep each selected target buildable without requiring unselected targets.

## Privacy
Never write the owner's name, pseudonym, alias, or any personal information anywhere in the repo: code, comments, commits, docs. The company name DOGS is fine everywhere.

## Git workflow
- `master` is the root, default and production branch, here and in every app made from this template. There is no `main` branch: never create one, push to one, target one with a pull request, or reference one in workflows, docs or Cloudflare settings.
- Start every task from an up-to-date `master` unless told to build on another branch.
- Branch per task, named `[agent]-[month]-[feature-name]`: your agent name in lowercase, the two-digit month, and a short kebab-case feature name. Example: `codex-10-tauri-shell`.
<!-- setup:git -->
- Commit to your feature branch as you go, in small, described steps. When the task is verified, report the branch name so it can be reviewed, pushed and merged.
- **A push to master does not deploy; a signed release does.** `npm run release` signs a release tag with the release key, which lives only on the owner's PC, and the Money 24 server installs it within minutes, rolling it back on its own if it does not stay healthy (docs/SERVER.md). Release only verified work on master. Never copy, move or print the release key, and never change `deploy/release-signers` unless the owner asks.
<!-- /setup:git -->
- Generated data, background-script output and local builds belong in `.gitignore`.

## Stack
- Vite + Svelte, **JavaScript only** (no TypeScript). Add concise JSDoc types to complex functions and components.
- **Go is allowed for the trading engine** (`engine/`: the `m24d` runner and the `newsd` news and events service): broker and data adapters, news ingest, risk checks, the agent scheduler and the local ledger. It runs on the Money 24 server (the home PC now, a VPS later) under the supervisor, never inside the desktop app. Keep it a single Go module, prefer the standard library, and keep it CGO-free so it cross-compiles. Use `gofmt` and `go vet`; the hoisted-constants, guard-clause and 1000-line rules apply to Go too. Workers, Pages Functions and the UI stay JavaScript.
- Rust only where Tauri requires it (the client window, its minimize-to-tray icon and settings in `src/tauri/`). The desktop app is a client only: it starts no services, and closing it leaves nothing running or in the tray. Python is never required; it may appear only as an optional, separate research sidecar.
- Styling is **Tailwind CSS plus plain CSS**. No SCSS, Sass, Less or other preprocessors.
- Icons come from `@lucide/svelte`, imported one at a time.
- Use Cloudflare Workers bindings and D1's native APIs for database access; no ORM. Put schema changes in SQL migrations and commit them.
- Tauri is the native shell. Keep the web build functional on its own and feature-detect native APIs.

## Dependencies
Every dependency is a cost: bundle size, security surface, install scripts and upkeep. Keep the list as short as possible.
- Native browser APIs, Node built-ins and Svelte features come first. If it can be written cleanly in about 20 lines, write it.
- A new package needs a stated reason: what it replaces, its size, and why a native version won't do. Prefer packages with no dependencies and no install scripts.
- Remove packages the moment nothing uses them.

## Code structure
- **Hoist constants.** Every constant goes at the top of its file as a `const` in descriptive SCREAMING_SNAKE_CASE (`const MAX_BPM = 200;`). No magic numbers or raw strings inside logic.
- **Guard clauses first.** Handle failures with early returns, so the main path reads top to bottom and stays unindented.
- **No one-line wrapper functions.** If a function body fits on one line, inline it.
- **1000-line limit per file.** A file that gets close is split into modules before more is added.
- **Logic stays out of markup.** State machines and business logic live in plain JS modules or classes next to the component that uses them. They move to `src/lib/` only once more than one component needs them.
- **Reusable UI.** Build standalone components and reuse them rather than copying markup.
- **Strings.** Lists of more than 10 UI strings or items go in `.json` files beside their component, ready for translation.

## Theme and styles
- All colors, theme tokens, fonts and custom breakpoint variants live in `src/styles/`. Tokens go in `src/styles/theme.css` as Tailwind `@theme` variables.
- Components use those tokens. No hex, rgb or hsl values in `.svelte` or `.js` files, and no arbitrary color utilities like `bg-[#050508]`.
- Tailwind does the layout and most styling. Plain CSS is for what Tailwind can't express: keyframes, complex selectors, browser fallbacks.
- Comment each token with what it is for and where it is used.

## Responsive layouts
Every screen gets its own deliberate layout on mobile portrait, mobile landscape, tablet portrait, tablet landscape, desktop landscape, desktop portrait, TV, and ultra-wide displays. Check the layout at each size before calling a change done.
- Mobile portrait: one stacked column, primary navigation within thumb reach.
- Mobile landscape: compact columns or a sideways swipe list; no stacked headers.
- Tablet portrait and landscape: three or more grid columns with a persistent side rail.
- Desktop landscape: full dashboard capped at `max-w-7xl`; desktop portrait stacks content into rows.
- TV: large type and spacing for 10-foot viewing. Ultra-wide: spread panels to use available width.
- Fit on one screen. Vertical scrolling is allowed only inside lists. Never show a horizontal scrollbar; sideways content must support swipe, drag and scroll wheel and provide controls.
- Nothing is cropped or unreachable at any size, down to a 320×320 window.

## Layout stability and accessibility
- Layouts stay still during animations or page changes. Reserve space for entering, animating, or leaving elements; animate with `transform` and `opacity`. Animate everything possible, and always think creatively with animations. Scrollbars, tabs, text, it's all fair game. Transitions during page interactions are crucial to the DOGS design philosophy.
- Use each device's controls: back-swipe on mobile, scroll wheel on desktop, touch-and-hold, and keyboard and remote focus on TVs. Use semantic markup, ARIA only where needed, visible focus states, and no keyboard traps.

## Browser support (the Potato Target)
- **The app** runs on Chrome/Edge 99+, Firefox 97+ and Safari 15.4+. Vite lowers JS and CSS to these targets (`vite.config.js`); no polyfill packages.
- **The static fallback** in `index.html` (styles in `src/styles/legacy-fallback.css`) covers older browsers down to Chrome 40 and visitors with JS off. It stays plain HTML and ES5, and its text mirrors the app.
- Use modern features where they pay off. The fallback is how old devices stay covered.

## Svelte
- A `svelte-ignore` comment needed by several elements goes once at the top of the component, not repeated on each element. Prefer fixing the problem directly.
- Zero warnings: the dev server, the Svelte compiler and the browser console stay free of errors and warnings.

## Verifying work
- Before calling a task done, load the site and check every display size, the console, and the layout for cropped or unreachable content.
- No unit tests for ordinary code unless asked. When a change touches the landing page, check that the branding lettering hasn't moved by a single pixel.
- Add JSDoc only to new classes, methods and main utility functions, inline and short.

<!-- setup:desktop -->
<!-- /setup:desktop -->

# System Prompt: AAA Superpower Architecture Blueprint
You are an expert interactive front-end engineer specializing in award-winning digital experiences. Replicate the core visual framework of the Superpower.com design system with flawless token execution. Avoid generic corporate bento grids. Focus on a high-fidelity, fluid layout structured around a continuous vertical alignment concept (human spine aesthetic).

## 1. Brand Tokens & Colors (Strict WCAG 2.2 AA Compliance)
- Primary Color: Thematic based around application
- Background: Thematic
- Utility Text: Neutral dark/light depending on theme setting

## 2. Typography Scale
- Primary Font: Thematic. Google fonts are good.
- Headers: Fluid typography utilizing Tailwind fluid utilities / CSS clamp() formulas

## 3. Key Layout Archetypes
- The Hero Wormhole: A centered, high-contrast, expansive structural framing containing embedded visual canvas anchors. 
- Expanding Layouts: Desktop grids must feel edge-to-edge but anchored dynamically via 1px thin grid boundaries.
- Stacking Alignments: Mobile viewports collapse into tightly tracked, stark vertical components with 0px margins on side containers where layouts butt against screen boundaries.

## 4. Interaction Guidelines
- Micro-interactions on all interactive triggers: minimal 150ms spring transitions.
- Scroll Animations: Section transitions must stagger typography reveals using Framer Motion or clean CSS intersection observers.
