# Admin catalog

Administrators manage products, primary and add-on SKUs, prices, finite or unlimited inventory, and fixed shipping options that immediately determine the public purchase surfaces.

## User entry points

- `GET /admin/shop` aliases the admin commerce landing page.
- `GET /admin/products`, `GET /admin/products/new`, and `GET /admin/products/{id}` show catalog management surfaces.
- `POST /admin/products...` creates or updates products, SKUs, add-ons, inventory, pricing, and shipping options; dedicated `/delete` posts deactivate SKUs and shipping options.
- `GET /admin/catalog` is the catalog-wide image/availability landing. `POST /admin/catalog/{id}/images`, `/status`, and `/skus/{skuID}/status` import previews or toggle availability.
- `/shop/vending-signage` is a public, service-gated live configurator: title (20 characters), encoded URL (200 characters), real QR, local raster logo, Rye/Arial/Georgia fonts, and pinned artwork preview. It never saves/uploads customization or submits an order. Exact catalog photos remain separate references.

## Primary source path

- **Entry:** `internal/web/admin_commerce.go::Handler.adminProducts` — loads the admin catalog and routes agents to the colocated product, SKU, and shipping handlers.
- **Effect boundary:** `internal/commerce/catalog.go::Store.UpdateSKU` — representative durable catalog mutation; adjacent `Store` methods in the same file own products, add-ons, and shipping options.
- **Images:** `internal/web/admin_catalog.go::Handler.adminCatalogImage` — bounded authenticated multipart import through `internal/media.Import`, followed by slot ownership validation/persistence.

## Variants and gates

- Catalog administration requires an authenticated admin; the service-gated signage configurator is public.
- Every mutation requires a valid CSRF form.
- Primary SKUs are sellable variants; add-on SKUs attach only to eligible one-time primary selections.
- `inventory_count = NULL` means unlimited stock; a non-negative integer is finite inventory.
- Product type chooses one-time cart checkout versus direct subscription checkout.

## Effects and invariants

- Active product and SKU state controls public catalog visibility without deleting historical checkout or order data.
- SKU price and inventory changes affect public rendering and subsequent cart validation.
- SKU and shipping deletion handlers deactivate records rather than physically deleting them.
- Inactive shipping remains visible to administrators but is absent from public product views.
- Imports accept JPEG/PNG only (8 MiB, 20 MP), strip metadata, resize to maximum edge 1200 without upscaling, and use immutable content-hash filenames in `MEDIA_DIR`. Public serving confines access to that directory.
- Signage seeds once at service-enabled startup. Preview availability uses `Active` independently of inventory; saved previews match the exact size/stand combination. Generic product blocks, cart additions and checkout reject the signage product even when inventory exists. Existing signage products and later admin changes are never overwritten.
- Signage resolves by slug before the existing master-SKU fallback. `internal/web/signage.go::signagePreviewConfig` normalizes variant `OptionsJSON.preview` canvas dimensions, static blank-background paths, and fractional artwork bounds. Blank files live under `internal/web/static/images/signage/`, not catalog media; see README for sizes and JSON. Stand add-ons can use `{"role":"stand"}` independent of SKU.

## Verification

- **Focused check:** `go test ./internal/web -run '^(TestAdminProductManagementRequiresAdmin|TestProductViewHidesInactiveShippingFromPublic)$'`
- **Runtime path:** sign in as a disposable admin, create a one-time product and primary SKU, set finite inventory and shipping, inspect the public product, then deactivate the shipping option.
- **Evidence:** a non-admin receives access denied; the admin changes persist; public price, stock, and shipping reflect active catalog state while inactive records remain visible in admin history.
- **Image check:** `go test ./internal/media ./internal/commerce ./internal/web`; browser-smoke `/admin/catalog` uploads, resized dimensions, enabled/disabled states, generic product galleries, and signage size/stand preview swapping.
- Upload separate no-stand and stand images for each signage primary SKU. Product-default images are shown in generic product galleries, not substituted for exact signage previews.
- **Configurator check:** `go test ./internal/web -run 'TestSignage|TestVendingSignage'`; browser-smoke URL QR decoding and invalid-URL removal, logo upload/clear, all fonts, arbitrary-SKU JSON layout, and pinned desktop/mobile preview. Frontend composition is in `internal/web/static/signage-v1.js`; authored page is `internal/templates/services.templ`. Blank-background photos are user-supplied; absent assets use a labeled approximation.

## Gotchas

- Use authored `internal/templates/commerce.templ`, not generated `commerce_templ.go`, for UI changes.
- `requireAdminCommerce` is a shared gate, not the persistence layer.
- `UpdateSKU` is a routing seed, not an exhaustive effect list; product and shipping mutations are adjacent methods in `catalog.go`.
- Admin user CRUD and password policy are separate from commerce catalog management.
