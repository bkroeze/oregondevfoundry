# Oregon Dev Foundry

The standalone Go web application for [oregondevfoundry.com](https://oregondevfoundry.com). It serves the public site, role-aware accounts, contact inquiries, and a database-backed Stripe Embedded Checkout catalog for one-time products and monthly subscriptions.

## Architecture

- `cmd/server`: process startup, validated configuration, HTTP timeouts, signal handling, and graceful shutdown.
- `cmd/users`: non-interactive user CRUD with password input restricted to standard input.
- `internal/auth`: SQLite users, provider-neutral identities, bcrypt credentials, opaque sessions, roles, and customer-status derivation.
- `internal/commerce`: SQLite products, SKU variations and add-ons, fixed shipping, carts, immutable checkout snapshots, orders, subscriptions, inventory, referrals, confirmations, invitations, and idempotent webhook/delivery state.
- `internal/templates`: [templ](https://templ.guide/) source and generated Go for public and account pages.
- `internal/web`: routes, authentication and authorization boundaries, CSRF protection, secure cookies, embedded assets, request limits, and HTMX fallback.
- `internal/contact`: input validation, Cloudflare Turnstile verification, a testable `Sender` interface, and the production [`mailgun-go/v4`](https://github.com/mailgun/mailgun-go) implementation.
- `internal/payment`: a testable Stripe Checkout gateway for embedded one-time and monthly sessions plus signed webhook decoding.
- `internal/notifications`: purchaser-facing Mailgun template delivery for order status and account invitations.
- `internal/config`: environment loading, defaults, required-value checks, port bounds, Mailgun-region validation, grouped Stripe configuration, and public-origin validation.

The contact form is an ordinary HTML `POST` form first. With JavaScript available, HTMX swaps only the rendered form fragment and preserves the visual interaction. Without HTMX, the server returns the complete page with the same validation or delivery status, so the form remains accessible. Tests inject fake verification and mail implementations and never contact Mailgun or send real email.

### Meridian presale preview

`/meridian-presale` redirects to `/meridian-presale/`, which serves the original standalone campaign page without the ODF site layout or scripts. Its HTML and assets live in `internal/web/static/meridian-presale/` and are embedded in the server binary; rebuild and redeploy after changing them. Relative asset URLs resolve under `/meridian-presale/assets/`.

The imported preview retains its own navigation, styling, Google Fonts, and draft reward links unchanged; it does not initiate checkout.

## Requirements

- Go 1.24 or newer
- `just` (optional, but recommended)
- Docker (optional, for container builds)

The templ CLI is invoked through `go run` at a pinned version, so it does not need to be installed globally.

## Configuration

Copy the example and replace every placeholder:

```sh
cp .env.example .env
$EDITOR .env
```

| Variable | Required | Description |
| --- | --- | --- |
| `PORT` | No | HTTP port, default `8080`; must be from 1 through 65535. |
| `MAILGUN_API_KEY` | Yes | Private Mailgun API key. |
| `MAILGUN_DOMAIN` | Yes | Verified sending domain, such as `mg.oregondevfoundry.com`. |
| `MAILGUN_REGION` | No | `us` (default) or `eu`. |
| `CONTACT_TO` | Yes | Destination mailbox. Sandbox domains must authorize it. |
| `CONTACT_FROM` | Yes | Verified sender, including an optional display name. |
| `ORDER_FROM` | No | Verified purchaser-email sender; defaults to `CONTACT_FROM`. |
| `STRIPE_SECRET_KEY` | Checkout | Stripe server key. Configure all checkout variables together. |
| `STRIPE_PUBLISHABLE_KEY` | Checkout | Browser-safe Stripe key used by Embedded Checkout. |
| `STRIPE_WEBHOOK_SECRET` | Checkout | Signing secret for `POST /stripe/webhook`. |
| `PUBLIC_BASE_URL` | Checkout | Absolute public HTTP(S) origin used for Stripe returns and invitation links; no query or fragment. |
| `TURNSTILE_SITE_KEY` | Yes | Public Cloudflare Turnstile widget key. |
| `TURNSTILE_SECRET_KEY` | Yes | Private Turnstile verification key. |
| `IMAGE` | No | Image tag used by the Docker recipes. |
| `DATABASE_PATH` | No | SQLite path, default `data/oregon-dev-foundry.db`; the parent directory is created with user-only permissions. |
| `MEDIA_DIR` | No | Imported product image directory; defaults to `media` beside `DATABASE_PATH` (`data/media` locally). Must be writable and persistent. Docker defaults to `/data/media`. |
| `SESSION_COOKIE_SECURE` | No | `true` by default. Set `false` only for local plain-HTTP development. |
| `SERVICES_ENABLED` | No | Registers the public services catalog, AI Concierge, and vending-signage endpoints and shows the primary-navigation link when `true`; default `false`. |
| `TESTIMONIALS_ENABLED` | No | Renders the homepage testimonials section and serves its image assets when `true`; default `false`. |
| `PORTFOLIO_ENABLED` | No | Enables the Portfolio navigation and landing page, Circle Thrice Work story, and explicitly referenced story assets when `true`; default `false`. Keep disabled until publication is approved. |

Mailgun, Turnstile, and Stripe secrets remain server-side. Stripe configuration is optional as a group for local development without checkout; checkout routes return unavailable until all four checkout values are configured. Production Mailgun must contain active `order-status` and `purchase-account-invitation` templates using the variables sent by `internal/notifications`.

Configure the Stripe webhook endpoint for `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.async_payment_failed`, and `checkout.session.expired`. Expiration and asynchronous-payment failure events release reserved SKU inventory for unpaid Checkout Sessions.

## Development

```sh
just generate  # regenerate Go sources from all templ files
just dev       # watch templ files and restart through templ's development proxy
just run       # generate and run directly
```

The service logs its listen address. Stop it with `Ctrl-C`; `SIGINT` and `SIGTERM` trigger a bounded graceful shutdown.

Apply the default test product fixture (or provide another JSON fixture and database path):

```sh
just fixture
just fixture fixtures/another-product.json /tmp/oregon-dev-foundry.db
```

The fixture command creates or updates the product by slug or master SKU, then creates or updates its listed SKUs and shipping options. Records omitted from a fixture are left unchanged. Use `null` for an unlimited SKU inventory.


### Catalog images and slate signage

Visit `/admin` → **Catalog images & availability** (administrator login required), or open `/admin/catalog`. This page manages product and primary/add-on availability across the entire catalog without changing their other fields. Full product editing remains under `/admin/products`.

SKU and add-on **Option data (JSON)** editors display the stored JSON verbatim in multiline textareas, not the public-facing option summary.

Import a JPEG or PNG into a product default, primary SKU, or primary-plus-add-on image slot. Uploads are limited to 8 MiB and 20 million pixels, resized proportionally to a maximum 1200-pixel edge without upscaling, and re-encoded without original metadata. Files receive content-hash names in `MEDIA_DIR` and are served under `/media/products/`. Reimporting a slot replaces its association; previous immutable files remain on disk. Back up both the SQLite database and media directory.

With `SERVICES_ENABLED=true`, startup initializes the `vending-signage` catalog once: 4x4 Slate — Tabletop display and the wooden stand enabled; 12x8, 8x4, and 9x6 Slate disabled. Later admin changes are preserved. An existing product with that slug or the canonical `SLATE-SIGNAGE` master SKU is left untouched and served at `/shop/vending-signage`, so configure its variants manually if it predates this setup.

`/shop/vending-signage` remains a preview/inquiry page, not checkout. Its live preview generates a QR code from an HTTP(S) destination, fits a title (20 characters), and renders an optional local logo in light gray. Fonts are self-hosted Rye, Arial, and Georgia. URLs are limited to 200 characters after URL encoding; invalid destinations remove the QR. Logos accept PNG/JPEG/WebP up to 5 MiB, 16 megapixels, and 8192 pixels per side. Dark logo details become light engraving, transparency is preserved, and white backgrounds disappear. The title and logo sit above the QR, whose four-module quiet zone is left unmarked. The preview shows light engraving on dark slate, so it is not a reliable scanning test. Nothing is uploaded, saved, or submitted; leaving or reloading clears the design. Scan quality and final engraving require production confirmation.

The preview stays pinned while the controls scroll, including a compact preview on mobile. Saved catalog photos remain separate reference images for the exact size/stand combination. Seeded variants have zero inventory to prevent accidental unpriced purchases; preview selection uses enabled status independently of inventory. Generic product blocks, cart additions and new checkout attempts reject the signage product even if its inventory is changed. The [slate invoice pilot runbook](docs/slate-invoice-pilot.md) describes the private proof and payment handoff and the checks required before accepting payment.

#### Blank slate backgrounds and placement

Add blank photos to `internal/web/static/images/signage/`; these are embedded assets, so rebuild and redeploy after adding them. Use front-on images without lettering or QR artwork. WebP is recommended; PNG and JPEG also work. Suggested canvases and filenames:

| Size | Canvas pixels | Filename |
| --- | --- | --- |
| 4x4 | 1200 × 1200 | `slate-4x4-blank.webp` |
| 12x8 | 1200 × 800 | `slate-12x8-blank.webp` |
| 8x4 | 1200 × 600 | `slate-8x4-blank.webp` |
| 9x6 | 1200 × 800 | `slate-9x6-blank.webp` |

Optional stand versions use `slate-4x4-stand-blank.webp` (and the same pattern for other sizes). Keep the slate face in the same position and use the same canvas dimensions in both versions, because they share an artwork rectangle. Leave enough space for the stand outside that rectangle. These sizes describe the image canvas, not manufacturing dimensions.

In each primary variant's **Options JSON** under `/admin/products`, retain `size` and add optional `preview` settings:

```json
{
  "size": "4x4",
  "preview": {
    "width": 1200,
    "height": 1200,
    "background": "/static/images/signage/slate-4x4-blank.webp",
    "stand_background": "/static/images/signage/slate-4x4-stand-blank.webp",
    "artwork": {"x": 0.1, "y": 0.1, "width": 0.8, "height": 0.8}
  }
}
```

Only the paths and placement metadata live in JSON; image files do not need database imports. Omit paths until files exist. Without a usable blank image the preview is explicitly labeled a plain slate approximation; a selected stand is not pictured unless its blank image exists. Catalog reference photos are never used as blank backgrounds.

`width` and `height` must both be integers from 100 through 2400; otherwise both use the size defaults in the table. Unknown sizes default to 1200 × 1200. Artwork coordinates are fractions of the entire image, measured from its top-left: nonnegative `x`/`y`, positive `width`/`height`, and the rectangle must fit within 1 × 1. Invalid rectangles fall back to the centered 80% area shown above. Adjust this rectangle to the flat engravable face, avoiding edges, holes, and stands.

The page resolves the product by `vending-signage` slug, so production SKU codes may differ. Size/layout comes from variant JSON rather than SKU codes. An add-on can identify itself independently of its SKU with `{"role":"stand"}`; existing `SLATE-STAND` and `wooden-stand` conventions remain supported.

### User CRUD

The `users` recipe supports `list`, `show`, `create`, `update`, and `delete`. Passwords are never accepted in command arguments. Pipe them over standard input for create/update, or use the hidden prompt for password changes:

```sh
read -rsp "Password: " PASSWORD; printf '\n'
printf '%s\n' "$PASSWORD" | just users create ada "Ada Lovelace" user false
unset PASSWORD

just password ada

just users list
just users show ada
just users update ada "Ada Lovelace" client false
just users delete ada
```

`just password <username>` prompts for the new password twice without echoing either entry. It uses the configured `DATABASE_PATH` and revokes the user's active sessions after a successful change.

The final `true`/`false` value on `create` and `update` controls the purchase-history marker used to distinguish `New Customer` from `Customer`. Successful checkout fulfillment sets it automatically. Set `DATABASE_PATH` to manage a non-default database.
The underlying `go run ./cmd/users` commands also accept `--email` when creating or updating an account; passing an empty value during an update clears the email.
CLI deletion refuses users with active Stripe Checkout or subscription records; cancel those through the account deletion workflow first.

### Quality commands

```sh
just fmt        # templ fmt and gofmt
just test       # go test -race ./...
just lint       # go vet ./...
just build      # production-style static Go binary in bin/
just check      # generation consistency, format, tests, vet, and build
```

`just check` stops at the first failed step and exits nonzero. `bin/` is ignored. Generated `*_templ.go` files are source artifacts and should remain synchronized with their `.templ` inputs.

## HTTP behavior

| Method and path | Purpose |
| --- | --- |
| `GET /` | Render the public site, including process, work, company context, contact, and testimonials when `TESTIMONIALS_ENABLED=true`. |
| `GET /services`, `GET /services/ai-concierge`, `GET /shop/vending-signage` | Render service surfaces when `SERVICES_ENABLED=true`; otherwise the routes return `404`. |
| `GET /login` | Render username/password login and Visitor status. |
| `POST /login` | Validate CSRF and credentials, then start a session. |
| `POST /logout` | Validate CSRF and end the current session. |
| `GET /profile` | Authenticated user profile and applicable customer status. |
| `GET, POST /profile/password` | Change a non-admin password after current-password verification and revoke active sessions. |
| `GET, POST /profile/delete` | Delete the signed-in identity after canceling open Stripe checkouts and subscriptions; retain legal commerce/payment records. |
| `GET /client` | Client-only landing page. |
| `GET /admin` | Admin-only landing page. |
| `GET /admin/shop` | Admin landing alias for product, SKU, inventory, pricing, and fixed-shipping management. |
| `GET /admin/catalog`, `POST /admin/catalog/...` | Admin-only catalog-wide image imports and product/SKU availability controls; mutations require CSRF. |
| `GET /media/products/{filename}` | Serve normalized, immutable imported product images. |
| `GET, POST /admin/users...` | Admin-only user CRUD, account details, and order/subscription history; admin password changes remain CLI-only. |
| `GET, POST /admin/products...` | Admin-only product, SKU, inventory, pricing, and fixed-shipping management. |
| `GET /shop/{slug}` | Render an active product; signage redirects to preview or contact. |
| `GET /shop/blocks/{key}` | Render a purchase block by slug or SKU; signage redirects to preview or contact. |
| `GET /cart` | Review the one-time product cart. |
| `POST /cart/items...` | Add, update, or remove one-time cart items. |
| `POST /checkout` | Snapshot a cart and create one-time Embedded Checkout. |
| `POST /subscriptions/checkout` | Create a monthly Embedded Checkout session, excluding inquiry-only signage. |
| `GET /checkout/return` | Verify Stripe session state and render confirmation. |
| `POST /stripe/webhook` | Verify Stripe signatures and idempotently fulfill paid sessions. |
| `GET, POST /account/invite` | Activate an account requested during purchase. |
| `GET /styles.css` | Embedded stylesheet. |
| `GET /script.js` | Embedded navigation/year/HTMX integration script. |
| `GET /work/circlethrice` | Render the Circle Thrice engagement when `PORTFOLIO_ENABLED=true`; otherwise return `404`. |
| `GET /assets/work/circlethrice/{filename}` | Serve only story-referenced assets when the story is enabled; otherwise return `404`. |
| `GET /assets/testimonials/*` | Serve testimonial logos when `TESTIMONIALS_ENABLED=true`; otherwise the routes return `404`. |
| `GET /api/contact-config` | Return the public Turnstile site key. |
| `POST /api/contact` | Validate Turnstile and send the inquiry through Mailgun. |
| `GET /healthz` | Container health probe; returns `ok`. |
| `GET /up` | Compatibility health alias; returns `ok`. |

Contact requests are limited to 16 KiB. User fields have server-side length and email checks, the honeypot suppresses automated sends, provider operations are bounded, and provider details are logged rather than exposed in HTTP responses. A direct `mailto:` link remains visible if the form or an external provider is unavailable.

## Container deployment

For the existing production app on `host.barnlab.dev`, follow the [Coolify deployment runbook](docs/coolify-deploy.md). It uses the actual `/storage` bind and `/storage/data/odf_prod.db`, rather than the generic image defaults below, and covers cold backups, media storage, automatic migrations, admin credentials, verification, and rollback.

The Dockerfile uses a Go build stage and a small Alpine runtime containing CA certificates, the server, and the user-administration binary. The binaries run under an unprivileged numeric UID. Static assets and templates are embedded in the server; imported product images are stored separately in `/data/media`. SQLite data and imported images live under `/data`, which must be mounted persistently and backed up together. If overriding `DATABASE_PATH` or `MEDIA_DIR` through an env file, keep both on persistent mounts. The image exposes port `8080` and includes a `/healthz` health check.

```sh
just docker-build

# Before the first server start, create the initial administrator in the same volume.
read -rsp "Initial admin password: " PASSWORD; printf '\n'
printf '%s\n' "$PASSWORD" | docker run --rm -i \
  --entrypoint /usr/local/bin/users \
  -v odf-data:/data ghcr.io/bkroeze/oregon-dev-foundry:latest \
  create --username admin --display-name "Administrator" --role admin --password-stdin
unset PASSWORD

docker run --rm --env-file .env -p 8080:8080 \
  -v odf-data:/data ghcr.io/bkroeze/oregon-dev-foundry:latest

# Set IMAGE to the intended registry/repository before publishing.
IMAGE=ghcr.io/bkroeze/oregon-dev-foundry:latest just docker-push

# Build and push a release (TAG is required; replaces the tag in IMAGE).
just docker-release v1.2.3
```

Do not bake `.env` into an image or commit it. Configure production secrets through the deployment platform.

### Portfolio publication

The Circle Thrice story is a disabled scaffold. Enable it only after the story and its exact materials are approved for publication. `internal/web/portfolio.go` defines the story and its ordered Codex, Orrery, and Meridian still slots. Empty slots are not rendered. Add only approved public assets under `internal/web/static/assets/work/circlethrice/` and reference them from the corresponding slot with alt text, a caption and intrinsic dimensions, and set that slot public only after approval. Only referenced files are served, and only while the story is enabled. Attach each ordered media group to its story section. The optional Meridian video requires its public flag, an approved poster, transcript, silent MP4 and approved and dated start, midpoint and end stills. It loads only on a visitor's request; retain the dated stills for non-video access. The optional testimonial requires its approval flag, both approved paragraphs, attribution, and organization; otherwise the entire block is omitted. Do not store private notes or unapproved assets in the repository or public asset directory.
