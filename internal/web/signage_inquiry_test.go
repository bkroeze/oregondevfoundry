package web

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
)

// The approved invoice pilot keeps slate signage inquiry-only, even when catalog stock exists.
func TestSignageInvoicePilotRejectsGenericPurchases(t *testing.T) {
	handler, _, store, gateway, _ := commerceHandler(t)
	product, err := store.CreateProduct(t.Context(), commerce.ProductParams{Slug: "slate-signage", MasterSKU: "SLATE-SIGNAGE", Name: "Slate signage", Type: commerce.ProductTypeOneTime, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	stock := int64(3)
	sku, err := store.CreateSKU(t.Context(), commerce.SKUParams{ProductID: product.ID, SKU: "slate-4x4", Name: "Slate 4x4 QR Sign", Kind: commerce.SKUKindPrimary, PriceCents: 3000, Inventory: &stock, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/shop/slate-signage", "/shop/blocks/SLATE-SIGNAGE"} {
		response := serveWithCookies(handler, http.MethodGet, path, nil, nil)
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/shop/vending-signage" {
			t.Fatalf("%s = %d, location %q", path, response.Code, response.Header().Get("Location"))
		}
	}
	cookies := csrfCookies(t, handler, "/cart")
	added := serveForm(handler, http.MethodPost, "/cart/items", url.Values{"csrf_token": {cookies[csrfCookie].Value}, "sku": {sku.SKU}, "quantity": {"1"}}, cookies)
	if added.Code != http.StatusUnprocessableEntity {
		t.Fatalf("signage add = %d, want inquiry-only rejection", added.Code)
	}
	cart, err := store.CreateCart(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddCartItem(t.Context(), cart.Token, sku.ID, 1); err != nil {
		t.Fatal(err)
	}
	cookies[cartCookie] = &http.Cookie{Name: cartCookie, Value: cart.Token}
	checkout := serveForm(handler, http.MethodPost, "/checkout", url.Values{"csrf_token": {cookies[csrfCookie].Value}, "name": {"Slate Buyer"}, "email": {"buyer@example.com"}}, cookies)
	if checkout.Code != http.StatusUnprocessableEntity || len(gateway.created) != 0 {
		t.Fatalf("existing cart checkout = %d, sessions = %d", checkout.Code, len(gateway.created))
	}
}
