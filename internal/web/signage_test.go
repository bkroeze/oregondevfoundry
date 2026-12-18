package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
	"github.com/bkroeze/oregon-dev-foundry/internal/config"
	"github.com/bkroeze/oregon-dev-foundry/internal/templates"
)

func TestSignageSelectionUsesActiveNotInventory(t *testing.T) {
	zero := int64(0)
	product := commerce.Product{ID: 1, SKUs: []commerce.SKU{
		{ID: 10, Name: "12x8 Slate", Active: false},
		{ID: 11, Name: "4x4 Slate", Active: true, Inventory: &zero},
		{ID: 12, Name: "8x4 Slate", Active: true},
	}, Addons: []commerce.SKU{{ID: 20, SKU: "SLATE-STAND", Active: true, Inventory: &zero}}}
	data := signagePageData(product, nil)
	if len(data.Options) != 3 || data.Options[0].Active || data.Options[0].Selected || !data.Options[1].Selected || data.Options[2].Selected {
		t.Fatalf("unexpected selections: %+v", data.Options)
	}
	if !data.Available || !data.StandActive || data.StandID != "20" || data.ImageURL != "" {
		t.Fatalf("unexpected preview state: %+v", data)
	}
}

func TestSignageSelectionRecognizesLegacyStandSKU(t *testing.T) {
	data := signagePageData(commerce.Product{
		SKUs:   []commerce.SKU{{ID: 11, Name: "4x4 Slate", Active: true}},
		Addons: []commerce.SKU{{ID: 20, SKU: "wooden-stand", Active: true}},
	}, nil)
	if !data.StandActive || data.StandID != "20" {
		t.Fatalf("legacy stand was not recognized: %+v", data)
	}
}

func TestSignageImagesMatchExactConfiguration(t *testing.T) {
	product := commerce.Product{ID: 1, SKUs: []commerce.SKU{{ID: 11, Name: "4x4 Slate", Active: true}}, Addons: []commerce.SKU{{ID: 20, SKU: "SLATE-STAND", Active: true}}}
	images := []commerce.ProductImage{
		{ProductID: 1, Filename: "default.jpg"},
		{ProductID: 1, SKUID: 11, AddonSKUID: 21, Filename: "other-addon.jpg"},
		{ProductID: 2, SKUID: 11, Filename: "other-product.jpg"},
		{ProductID: 1, SKUID: 11, AddonSKUID: 20, Filename: "stand.jpg"},
	}
	data := signagePageData(product, images)
	if data.ImageURL != "" || data.Options[0].ImageURL != "" || data.Options[0].StandImageURL != "/media/products/stand.jpg" {
		t.Fatalf("unexpected image fallback: %+v", data)
	}
	images = append(images, commerce.ProductImage{ProductID: 1, SKUID: 11, Filename: "slate.jpg"})
	data = signagePageData(product, images)
	if data.ImageURL != "/media/products/slate.jpg" || !strings.Contains(data.ImageAlt, "4x4 Slate") {
		t.Fatalf("initial image not selected: %+v", data)
	}
}

func TestSignageUnavailableAndAccessiblePreviewFields(t *testing.T) {
	data := signagePageData(commerce.Product{SKUs: []commerce.SKU{{ID: 11, Name: "4x4 Slate", Active: false}}}, nil)
	if data.Available || data.StandActive || data.Options[0].Selected {
		t.Fatalf("inactive options must not be selected: %+v", data)
	}
	var output bytes.Buffer
	if err := templates.VendingSignagePage(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	for _, attribute := range []string{`maxlength="20"`, `type="url"`, `for="signage-title"`, `for="signage-destination"`, `data-signage-empty`, `disabled`, `href="/#contact"`} {
		if !strings.Contains(html, attribute) {
			t.Errorf("missing field/control attribute %q", attribute)
		}
	}
	for _, forbidden := range []string{`qr-grid`, `qr-mock`, `action="/cart/items"`, `action="/checkout"`, `name="frame"`, `name="magnets"`} {
		if strings.Contains(html, forbidden) {
			t.Errorf("unexpected obsolete or purchasing UI %q", forbidden)
		}
	}
}

// The approved pilot must reject overlong destinations instead of silently truncating a paste.
func TestSignageURLInputAcceptsUntruncatedPaste(t *testing.T) {
	var output bytes.Buffer
	if err := templates.VendingSignagePage(templates.SignagePageData{}).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	input := regexp.MustCompile(`<input\b[^>]*\bid="signage-destination"[^>]*>`).FindString(output.String())
	if input == "" {
		t.Fatal("destination input is missing")
	}
	if regexp.MustCompile(`\bmaxlength\s*=`).MatchString(input) {
		t.Fatal("destination input must not truncate a pasted URL")
	}
}

// The engraving-layout change needs a fresh preview script without breaking cached pages.
func TestSignagePreviewServesNewAndPreviousScripts(t *testing.T) {
	users := testStore(t)
	catalog, err := commerce.New(users.DB())
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandlerWithCommerce(config.Config{ServicesEnabled: true}, &fakeSender{}, fakeVerifier{}, users, catalog, nil, nil)
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/shop/vending-signage", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `src="/static/signage-v2.js"`) {
		t.Fatalf("preview did not load the new script: status %d", page.Code)
	}
	for _, asset := range []string{"/static/signage-v2.js", "/static/signage-v1.js"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, asset, nil))
		if response.Code != http.StatusOK || response.Body.Len() == 0 {
			t.Fatalf("%s: status %d, %d bytes", asset, response.Code, response.Body.Len())
		}
	}
}

func TestVendingSignagePageUsesExistingMasterSKU(t *testing.T) {
	users := testStore(t)
	catalog, err := commerce.New(users.DB())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.CreateProduct(t.Context(), commerce.ProductParams{
		Slug: "slate-signage", MasterSKU: "SLATE-SIGNAGE", Name: "Slate Vendor Signage",
		Type: commerce.ProductTypeOneTime, Active: true,
	}); err != nil {
		t.Fatal(err)
	}
	handler := NewHandlerWithCommerce(config.Config{ServicesEnabled: true}, &fakeSender{}, fakeVerifier{}, users, catalog, nil, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/shop/vending-signage", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `data-signage`) {
		t.Fatalf("response does not render signage page: %s", response.Body.String())
	}
}

func TestSignagePreviewDefaults(t *testing.T) {
	for _, tc := range []struct {
		size   string
		height int
	}{
		{"4x4", 1200},
		{"12x8", 800},
		{"8x4", 600},
		{"9x6", 800},
		{"unknown", 1200},
	} {
		t.Run(tc.size, func(t *testing.T) {
			got := signagePreviewConfig(`{"size":"` + tc.size + `"}`)
			want := signagePreview{
				Width: 1200, Height: tc.height,
				Artwork: signageArtwork{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8},
			}
			if got != want {
				t.Fatalf("config=%+v, want %+v", got, want)
			}
		})
	}
}

func TestSignagePreviewUsesArbitrarySKUMetadata(t *testing.T) {
	product := commerce.Product{
		ID: 31,
		SKUs: []commerce.SKU{{
			ID: 91, SKU: "PRODUCTION-CUSTOM-91", Name: "Custom plaque", Active: true,
			OptionsJSON: `{"size":"9x6","preview":{"width":1800,"height":1200,"background":"/static/images/signage/custom-blank.webp","stand_background":"/static/images/signage/custom-stand.webp","artwork":{"x":0,"y":0.2,"width":1,"height":0.6}}}`,
		}},
		Addons: []commerce.SKU{
			{ID: 32, SKU: "SLATE-STAND", Active: true},
			{ID: 33, SKU: "PRODUCTION-BASE", Active: true, OptionsJSON: `{"role":"stand"}`},
		},
	}
	data := signagePageData(product, []commerce.ProductImage{
		{ProductID: 31, SKUID: 91, AddonSKUID: 33, Filename: "reference.jpg"},
	})
	if data.StandID != "33" || !data.StandActive || len(data.Options) != 1 || !data.Options[0].Selected {
		t.Fatalf("metadata selection=%+v", data)
	}
	var got signagePreview
	if err := json.Unmarshal([]byte(data.Options[0].ConfigJSON), &got); err != nil {
		t.Fatal(err)
	}
	want := signagePreview{
		Width: 1800, Height: 1200,
		Background:      "/static/images/signage/custom-blank.webp",
		StandBackground: "/static/images/signage/custom-stand.webp",
		Artwork:         signageArtwork{X: 0, Y: 0.2, Width: 1, Height: 0.6},
	}
	if got != want {
		t.Fatalf("config=%+v, want %+v", got, want)
	}
	if data.Options[0].StandImageURL != "/media/products/reference.jpg" {
		t.Fatal("metadata stand must retain its exact catalog reference photo")
	}
}

func TestSignagePreviewRejectsMalformedConfiguration(t *testing.T) {
	defaultArtwork := signageArtwork{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8}
	for _, preview := range []string{
		`null`,
		`"invalid"`,
		`{"width":"large","height":800}`,
		`{"width":0,"height":800}`,
		`{"width":1200}`,
		`{"width":-10,"height":800}`,
		`{"width":2401,"height":800}`,
		`{"width":1200,"height":99}`,
		`{"width":1200.5,"height":800}`,
		`{"width":1e100,"height":800}`,
		`{"artwork":{"x":-0.1,"y":0,"width":0.8,"height":0.8}}`,
		`{"artwork":{"x":0.5,"y":0,"width":0.8,"height":0.8}}`,
		`{"artwork":{"x":0,"y":0.5,"width":0.8,"height":0.8}}`,
		`{"artwork":{"width":0,"height":0.8}}`,
		`{"artwork":{"width":0.8,"height":-1}}`,
	} {
		t.Run(preview, func(t *testing.T) {
			got := signagePreviewConfig(`{"size":"8x4","preview":` + preview + `}`)
			want := signagePreview{Width: 1200, Height: 600, Artwork: defaultArtwork}
			if got != want {
				t.Fatalf("config=%+v, want %+v", got, want)
			}
		})
	}
	for _, options := range []string{"", "{", "null", "[]", `{"size":12}`, `{"size":"8x4",`} {
		got := signagePreviewConfig(options)
		if got.Width != 1200 || got.Height != 1200 || got.Artwork != defaultArtwork {
			t.Errorf("malformed options %q produced %+v", options, got)
		}
	}
}

func TestSignagePreviewRestrictsBackgroundsToLocalStaticImages(t *testing.T) {
	for _, value := range []string{
		"https://example.com/slate.webp", "//example.com/slate.webp", "javascript:alert(1)",
		"data:image/svg+xml,test", "/media/products/slate.webp", "/static/images/../private.webp",
		"/static/images/%2e%2e/private.webp", "/static/images/a%2fb.webp", "/static/images/a\\b.webp",
		"/static/images/slate.webp?remote=true", "/static/images/slate.webp#fragment",
		"/static/images//slate.webp", "/static/images/slate\n.webp", "/static/images/",
	} {
		t.Run(value, func(t *testing.T) {
			options, err := json.Marshal(map[string]any{
				"preview": map[string]string{"background": value, "stand_background": value},
			})
			if err != nil {
				t.Fatal(err)
			}
			got := signagePreviewConfig(string(options))
			if got.Background != "" || got.StandBackground != "" {
				t.Fatalf("unsafe background accepted: %+v", got)
			}
		})
	}
}

func TestVendingSignagePageResolvesSlugWithArbitraryMasterSKU(t *testing.T) {
	users := testStore(t)
	catalog, err := commerce.New(users.DB())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.CreateProduct(t.Context(), commerce.ProductParams{
		Slug: "vending-signage", MasterSKU: "PRODUCTION-SIGN-703", Name: "Production Signage",
		Type: commerce.ProductTypeOneTime, Active: true,
	}); err != nil {
		t.Fatal(err)
	}
	handler := NewHandlerWithCommerce(config.Config{ServicesEnabled: true}, &fakeSender{}, fakeVerifier{}, users, catalog, nil, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/shop/vending-signage", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
}
