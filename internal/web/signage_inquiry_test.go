package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
	"github.com/bkroeze/oregon-dev-foundry/internal/config"
)

// The approved invoice pilot keeps slate signage inquiry-only, even when catalog stock exists.
func TestSignageInvoicePilotRejectsGenericPurchases(t *testing.T) {
	handler, users, store, gateway, mailer := commerceHandler(t)
	product, err := store.CreateProduct(t.Context(), commerce.ProductParams{Slug: "slate-signage", MasterSKU: "SLATE-SIGNAGE", Name: "Slate signage", Type: commerce.ProductTypeOneTime, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	stock := int64(3)
	sku, err := store.CreateSKU(t.Context(), commerce.SKUParams{ProductID: product.ID, SKU: "slate-4x4", Name: "Slate 4x4 QR Sign", Kind: commerce.SKUKindPrimary, PriceCents: 3000, Inventory: &stock, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		h := NewHandlerWithCommerce(config.Config{ServicesEnabled: enabled}, &fakeSender{}, fakeVerifier{}, users, store, gateway, mailer)
		for _, path := range []string{"/shop/slate-signage", "/shop/blocks/SLATE-SIGNAGE"} {
			response := serveWithCookies(h, http.MethodGet, path, nil, nil)
			want := "/#contact"
			if enabled {
				want = "/shop/vending-signage"
			}
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != want {
				t.Fatalf("%s = %d, location %q, want %q", path, response.Code, response.Header().Get("Location"), want)
			}
			destination := serveWithCookies(h, http.MethodGet, stringsBeforeHash(want), nil, nil)
			if destination.Code != http.StatusOK || (!enabled && !strings.Contains(destination.Body.String(), `id="contact"`)) {
				t.Fatalf("%s: inquiry destination status %d", path, destination.Code)
			}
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
	_, err = store.UpdateProduct(t.Context(), product.ID, commerce.ProductParams{Slug: product.Slug, MasterSKU: product.MasterSKU, Name: product.Name, Type: commerce.ProductTypeSubscription, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	subscription := serveForm(handler, http.MethodPost, "/subscriptions/checkout", url.Values{"csrf_token": {cookies[csrfCookie].Value}, "sku": {sku.SKU}, "name": {"Slate Buyer"}, "email": {"buyer@example.com"}}, cookies)
	if subscription.Code != http.StatusUnprocessableEntity || len(gateway.created) != 0 {
		t.Fatalf("subscription checkout = %d, sessions = %d", subscription.Code, len(gateway.created))
	}
}

func stringsBeforeHash(path string) string {
	if path == "/#contact" {
		return "/"
	}
	return path
}

func TestSignageInquiryRedirectRequiresMatchingActivePreview(t *testing.T) {
	for _, active := range []bool{false, true} {
		t.Run(strconv.FormatBool(active), func(t *testing.T) {
			_, users, store, gateway, mailer := commerceHandler(t)
			_, err := store.CreateProduct(t.Context(), commerce.ProductParams{Slug: "slate-signage", MasterSKU: "SLATE-SIGNAGE", Name: "Slate signage", Type: commerce.ProductTypeOneTime, Active: true})
			if err != nil {
				t.Fatal(err)
			}
			_, err = store.CreateProduct(t.Context(), commerce.ProductParams{Slug: "vending-signage", MasterSKU: "OTHER-SLATE", Name: "Other signage", Type: commerce.ProductTypeOneTime, Active: active})
			if err != nil {
				t.Fatal(err)
			}
			h := NewHandlerWithCommerce(config.Config{ServicesEnabled: true}, &fakeSender{}, fakeVerifier{}, users, store, gateway, mailer)
			for _, path := range []string{"/shop/slate-signage", "/shop/blocks/SLATE-SIGNAGE"} {
				response := serveWithCookies(h, http.MethodGet, path, nil, nil)
				if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/#contact" {
					t.Fatalf("%s: status %d, destination %q", path, response.Code, response.Header().Get("Location"))
				}
				contact := serveWithCookies(h, http.MethodGet, "/", nil, nil)
				if contact.Code != http.StatusOK || !strings.Contains(contact.Body.String(), `id="contact"`) {
					t.Fatalf("contact destination status %d", contact.Code)
				}
			}
		})
	}
}
