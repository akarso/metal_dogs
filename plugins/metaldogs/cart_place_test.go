package metaldogs

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/akarso/shopanda/internal/platform/apperror"
	"github.com/akarso/shopanda/internal/platform/pluginwrite"
	"github.com/akarso/shopanda/pkg/extapi"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

func TestPlace_WriteGrantOnlyOnAddItem(t *testing.T) {
	cart := &qtyCart{}
	catalog := &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}
	host := &surface{cart: cart, catalog: catalog}
	p := New()
	p.host = host
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/customizer/designs/x/add-to-cart", nil)
	parent := pluginwrite.Grant(context.Background(), "other", "other.field")
	url, err := p.Place(parent, rec, req, "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	if err != nil {
		t.Fatal(err)
	}
	if url != "/cart" {
		t.Fatalf("url=%q", url)
	}
	if host.writeCalls != 1 || cart.addCalls != 1 || cart.ensureCalls != 1 || cart.upsertCalls != 0 || cart.deleteCalls != 0 {
		t.Fatalf("writes=%d add=%d ensure=%d upsert=%d delete=%d", host.writeCalls, cart.addCalls, cart.ensureCalls, cart.upsertCalls, cart.deleteCalls)
	}
	if _, ok := pluginwrite.For(cart.ensureCtx, ports.DesignIDFieldCode); ok {
		t.Fatal("EnsureStorefrontCart carried the design write grant")
	}
	if _, ok := pluginwrite.For(catalog.ctx, ports.DesignIDFieldCode); ok {
		t.Fatal("FindVariants carried the design write grant")
	}
	if who, ok := pluginwrite.For(cart.addCtx, ports.DesignIDFieldCode); !ok || who != PluginName {
		t.Fatalf("AddItem grant = %q ok=%v", who, ok)
	}
	if cart.lastOpts.UpdatedBy != "guest" {
		t.Fatalf("UpdatedBy=%q", cart.lastOpts.UpdatedBy)
	}
	if _, ok := pluginwrite.For(cart.addCtx, "other.field"); ok {
		t.Fatal("AddItem kept a grant it did not create")
	}
}

func TestPlace_SameDesignDoesNotWrite(t *testing.T) {
	cart := &qtyCart{ensureView: &extapi.CartView{
		ID: "c1",
		Items: []extapi.CartLineView{{
			VariantID:  "v",
			Quantity:   1,
			Extensions: []extapi.CartLineExtension{{Code: ports.DesignIDFieldCode, Value: "design-a"}},
		}},
	}}
	host := &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	p := New()
	p.host = host
	url, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	if err != nil {
		t.Fatal(err)
	}
	if url != "/cart" || cart.addCalls != 0 || host.writeCalls != 0 || cart.upsertCalls != 0 {
		t.Fatalf("url=%q add=%d writes=%d upsert=%d", url, cart.addCalls, host.writeCalls, cart.upsertCalls)
	}
}

func TestPlace_OtherDesignConflictsWithoutWrite(t *testing.T) {
	cart := &qtyCart{ensureView: &extapi.CartView{
		ID: "c1",
		Items: []extapi.CartLineView{{
			VariantID:  "v",
			Quantity:   1,
			Extensions: []extapi.CartLineExtension{{Code: ports.DesignIDFieldCode, Value: "design-b"}},
		}},
	}}
	host := &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	p := New()
	p.host = host
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrConflict {
		t.Fatalf("err=%v", err)
	}
	if cart.addCalls != 0 || host.writeCalls != 0 || cart.upsertCalls != 0 || cart.deleteCalls != 0 {
		t.Fatalf("add=%d writes=%d upsert=%d delete=%d", cart.addCalls, host.writeCalls, cart.upsertCalls, cart.deleteCalls)
	}
}

func TestPlace_UpdatedByFollowsCartCustomer(t *testing.T) {
	cart := &qtyCart{ensureView: &extapi.CartView{ID: "c1", CustomerID: " cust-9 "}}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	if _, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack}); err != nil {
		t.Fatal(err)
	}
	if cart.lastOpts.UpdatedBy != "cust-9" {
		t.Fatalf("UpdatedBy=%q", cart.lastOpts.UpdatedBy)
	}
}

func TestPlace_EmptySlugBlocks(t *testing.T) {
	cart := &qtyCart{}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": ""}}}
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrUnprocessable || de.Message != "product is not available" {
		t.Fatalf("err=%v", err)
	}
	if cart.ensureCalls != 0 || cart.discardCalls != 0 {
		t.Fatalf("ensure=%d discard=%d", cart.ensureCalls, cart.discardCalls)
	}
}

func TestPlace_OtherProductSkipsTee(t *testing.T) {
	cart := &qtyCart{}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": "other-shirt"}}}
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrUnprocessable || de.Message != "variant is not part of the custom tee" {
		t.Fatalf("err=%v", err)
	}
	if cart.ensureCalls != 0 || cart.discardCalls != 0 {
		t.Fatalf("ensure=%d discard=%d", cart.ensureCalls, cart.discardCalls)
	}
}

func TestPlace_HiddenTeeBlocks(t *testing.T) {
	cart := &qtyCart{}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{hidden: map[string]string{"v": customTeeSlug}}}
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrUnprocessable || de.Message != "product is not available" {
		t.Fatalf("err=%v", err)
	}
	if cart.ensureCalls != 0 {
		t.Fatal("EnsureStorefrontCart ran for an unreadable product")
	}
}

func TestPlace_FailedFirstAddDiscardsEmptyGuestCart(t *testing.T) {
	cart := &qtyCart{addErr: apperror.Validation("no stock")}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	rec := httptest.NewRecorder()
	_, err := p.Place(context.Background(), rec, httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrUnprocessable {
		t.Fatalf("err=%v", err)
	}
	if cart.discardCalls != 1 || cart.discardID != "cart-1" || cart.ensureCalls != 1 {
		t.Fatalf("discard=%d id=%q ensure=%d", cart.discardCalls, cart.discardID, cart.ensureCalls)
	}
}

func TestPlace_FailedAddOnEmptyCustomerCartDoesNotDiscard(t *testing.T) {
	cart := &qtyCart{
		addErr:     apperror.Validation("no stock"),
		ensureView: &extapi.CartView{ID: "c1", CustomerID: "cust-9"},
	}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	if err == nil {
		t.Fatal("expected add failure")
	}
	if cart.discardCalls != 0 || cart.addCalls != 1 {
		t.Fatalf("discard=%d add=%d", cart.discardCalls, cart.addCalls)
	}
}

func TestPlace_FailedAddOnFilledCartDoesNotDiscard(t *testing.T) {
	cart := &qtyCart{
		addErr: apperror.Validation("no stock"),
		ensureView: &extapi.CartView{
			ID:    "c1",
			Items: []extapi.CartLineView{{VariantID: "shirt", Quantity: 1}},
		},
	}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	if err == nil {
		t.Fatal("expected add failure")
	}
	if cart.discardCalls != 0 || cart.addCalls != 1 {
		t.Fatalf("discard=%d add=%d", cart.discardCalls, cart.addCalls)
	}
}

func TestPlace_ParallelSameVariantSeesOwnPendingDesign(t *testing.T) {
	repo := &recordingDesignRepo{}
	p := New()
	p.designs = &application.DesignService{Designs: repo}
	cart := &pendingValidateCart{plugin: p, enter: make(chan struct{}, 2), goOn: make(chan struct{})}
	p.host = quietHost{
		cart:    cart,
		catalog: fixedTeeCatalog{},
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, designID := range []string{"design-a", "design-b"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: id, TeeColour: domain.TeeBlack})
			if err != nil {
				errs <- err
			}
		}(designID)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-cart.enter:
		case <-time.After(2 * time.Second):
			t.Fatal("Place did not reach AddItem")
		}
	}
	close(cart.goOn)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	repo.mu.Lock()
	seen := append([]string(nil), repo.ids...)
	repo.mu.Unlock()
	if len(seen) != 2 || !hasBoth(seen, "design-a", "design-b") {
		t.Fatalf("designs loaded during cart.validate = %v", seen)
	}
}

func hasBoth(ids []string, a, b string) bool {
	var sawA, sawB bool
	for _, id := range ids {
		switch id {
		case a:
			sawA = true
		case b:
			sawB = true
		}
	}
	return sawA && sawB
}

type quietHost struct {
	cart    pluginsdk.CartPort
	catalog pluginsdk.CatalogPort
}

func (h quietHost) Cart() (pluginsdk.CartPort, bool) { return h.cart, h.cart != nil }
func (h quietHost) Catalog() (pluginsdk.CatalogPort, bool) {
	return h.catalog, h.catalog != nil
}
func (quietHost) CatalogSeed() (pluginsdk.CatalogSeedPort, bool) { return nil, false }
func (quietHost) BootstrapDB() (*sql.DB, bool)                   { return nil, false }
func (quietHost) WithPluginWrite(ctx context.Context, pluginName string, fieldCodes ...string) context.Context {
	return pluginwrite.Grant(ctx, pluginName, fieldCodes...)
}
func (quietHost) Logger() pluginsdk.Logger { return nil }

type fixedTeeCatalog struct{}

func (fixedTeeCatalog) FindVariant(ctx context.Context, id string) (*extapi.CatalogVariant, error) {
	found, err := fixedTeeCatalog{}.FindVariants(ctx, []string{id})
	if err != nil {
		return nil, err
	}
	return found[id], nil
}

func (fixedTeeCatalog) FindVariants(_ context.Context, ids []string) (map[string]*extapi.CatalogVariant, error) {
	out := make(map[string]*extapi.CatalogVariant, len(ids))
	for _, id := range ids {
		out[id] = &extapi.CatalogVariant{ID: id, ProductSlug: customTeeSlug, ProductVisible: true, SKU: "MDOGS-TEE-BLK-M"}
	}
	return out, nil
}

func (fixedTeeCatalog) FindProduct(context.Context, string) (*extapi.CatalogProduct, error) {
	return nil, nil
}

// Both AddItem calls block until the test releases them, so the two cart.validate hooks overlap.
type pendingValidateCart struct {
	plugin *Plugin
	enter  chan struct{}
	goOn   chan struct{}
}

func (c *pendingValidateCart) AddItem(_ context.Context, cartID, _, variantID string, quantity int, opts pluginsdk.CartAddItemOpts) error {
	c.enter <- struct{}{}
	<-c.goOn
	exts := make([]extapi.CartLineExtension, len(opts.Extensions))
	for i, e := range opts.Extensions {
		exts[i] = extapi.CartLineExtension{Code: e.Code, Value: e.Value}
	}
	hctx := &extapi.HookContext{}
	hctx.Set("cart", &extapi.CartView{
		ID:    cartID,
		Items: []extapi.CartLineView{{VariantID: variantID, Quantity: quantity}},
	})
	hctx.Set("pending_line", &extapi.PendingCartLine{
		VariantID:  variantID,
		Quantity:   quantity,
		Extensions: exts,
	})
	return c.plugin.onCartValidate(hctx)
}

func (c *pendingValidateCart) Get(context.Context, string, string) (*extapi.CartView, error) {
	return &extapi.CartView{ID: "cart-1"}, nil
}

func (c *pendingValidateCart) EnsureActive(context.Context, string, string) (*extapi.CartView, error) {
	return &extapi.CartView{ID: "cart-1"}, nil
}

func (c *pendingValidateCart) EnsureStorefrontCart(context.Context, http.ResponseWriter, *http.Request, string) (*extapi.CartView, error) {
	return &extapi.CartView{ID: "cart-1"}, nil
}

func (c *pendingValidateCart) DiscardEmptyGuestCart(context.Context, http.ResponseWriter, *http.Request, string) error {
	return nil
}

func (c *pendingValidateCart) DeleteLineExtension(context.Context, string, string, string, string) error {
	return nil
}

func (c *pendingValidateCart) UpsertLineExtension(context.Context, string, string, string, []pluginsdk.CartExtensionValue, string) error {
	return nil
}

type recordingDesignRepo struct {
	mu  sync.Mutex
	ids []string
}

func (r *recordingDesignRepo) GetByID(_ context.Context, id string) (domain.Design, bool, error) {
	r.mu.Lock()
	r.ids = append(r.ids, id)
	r.mu.Unlock()
	return domain.Design{}, false, nil
}

func (r *recordingDesignRepo) Insert(context.Context, domain.Design) error { return nil }
func (r *recordingDesignRepo) UpdateEditable(context.Context, domain.Design, string, time.Time, time.Time) error {
	return nil
}
func (r *recordingDesignRepo) CreateBound(context.Context, domain.Design, time.Time) error {
	return nil
}
func (r *recordingDesignRepo) ReplaceSource(context.Context, domain.Design, string, time.Time, time.Time) (string, error) {
	return "", nil
}

func TestPlace_TeeColourMustMatchVariant(t *testing.T) {
	cases := []struct {
		name, sku, tee string
		ok             bool
		message        string // refusal; "" = the colour mismatch
	}{
		{name: "black on black", sku: "MDOGS-TEE-BLK-M", tee: domain.TeeBlack, ok: true},
		{name: "pre-C8 design on black", sku: "MDOGS-TEE-BLK-M", tee: "", ok: true},
		{name: "white on white", sku: "MDOGS-TEE-WHT-M", tee: domain.TeeWhite, ok: true},
		{name: "white on black", sku: "MDOGS-TEE-BLK-M", tee: domain.TeeWhite},
		{name: "black on white", sku: "MDOGS-TEE-WHT-M", tee: domain.TeeBlack},
		{name: "pre-E7 size-only sku", sku: "MDOGS-TEE-M", tee: domain.TeeBlack, message: "variant has no tee colour"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cart := &qtyCart{}
			host := &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}, skus: map[string]string{"v": tc.sku}}}
			p := New()
			p.host = host
			_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: tc.tee})
			if tc.ok {
				if err != nil || cart.addCalls != 1 {
					t.Fatalf("err=%v add=%d", err, cart.addCalls)
				}
				return
			}
			var de *application.DesignError
			want := tc.message
			if want == "" {
				want = "tee colour does not match the design"
			}
			if !errors.As(err, &de) || de.Code != application.DesignErrDesignMismatch || de.Message != want {
				t.Fatalf("err=%v", err)
			}
			if cart.ensureCalls != 0 || cart.addCalls != 0 || host.writeCalls != 0 {
				t.Fatalf("cart touched: ensure=%d add=%d writes=%d", cart.ensureCalls, cart.addCalls, host.writeCalls)
			}
		})
	}
}

func TestPlace_WritesDesignLabel(t *testing.T) {
	cart := &qtyCart{}
	host := &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	p := New()
	p.host = host
	design := domain.Design{ID: "design-a", TeeColour: domain.TeeBlack, Texts: map[string]string{"dog_name": "Burek", "bottom_title": "Szef"}}
	if _, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", design); err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, ext := range cart.lastOpts.Extensions {
		got[ext.Code] = ext.Value
	}
	if len(got) != 2 || got[ports.DesignIDFieldCode] != "design-a" || got[ports.DesignLabelFieldCode] != "Burek" {
		t.Fatalf("extensions = %+v", cart.lastOpts.Extensions)
	}
	if who, ok := pluginwrite.For(cart.addCtx, ports.DesignLabelFieldCode); !ok || who != PluginName {
		t.Fatalf("AddItem label grant = %q ok=%v", who, ok)
	}
}

func TestPlace_NoDogNameNoLabel(t *testing.T) {
	for _, name := range []string{"", "   "} {
		cart := &qtyCart{}
		host := &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
		p := New()
		p.host = host
		design := domain.Design{ID: "design-a", TeeColour: domain.TeeBlack, Texts: map[string]string{"dog_name": name}}
		if _, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", design); err != nil {
			t.Fatal(err)
		}
		if len(cart.lastOpts.Extensions) != 1 || cart.lastOpts.Extensions[0].Code != ports.DesignIDFieldCode {
			t.Fatalf("name %q: extensions = %+v", name, cart.lastOpts.Extensions)
		}
	}
}

// A dog name past the label field's 40 characters must not make the design unbuyable.
func TestPlace_LongDogNameLabelCutToFieldLimit(t *testing.T) {
	cases := []struct{ name, want string }{
		// 46 runes; the cut keeps the first 40.
		{"Łaciatek Żółwik Zbyszek Kazimierz Wielki Długi", "Łaciatek Żółwik Zbyszek Kazimierz Wielki"},
		// rune 40 is a space: cut, then trimmed to 39.
		{strings.Repeat("a", 39) + " bbbbb", strings.Repeat("a", 39)},
	}
	re := regexp.MustCompile(designLabelPattern)
	for _, tc := range cases {
		cart := &qtyCart{}
		p := New()
		p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
		design := domain.Design{ID: "design-a", TeeColour: domain.TeeBlack, Texts: map[string]string{"dog_name": tc.name}}
		if _, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", design); err != nil {
			t.Fatal(err)
		}
		var label string
		for _, ext := range cart.lastOpts.Extensions {
			if ext.Code == ports.DesignLabelFieldCode {
				label, _ = ext.Value.(string)
			}
		}
		if label != tc.want || !re.MatchString(label) {
			t.Fatalf("name %q: label %q (%d runes), want %q", tc.name, label, utf8.RuneCountInString(label), tc.want)
		}
	}
}

// A not-found from the cart port: only a cart that is really gone is unavailable (the page keeps the
// design and offers another try); a missing variant or product row is unprocessable, which a retry
// does not fix. Neither is not_found, which the page reads as a gone design.
func TestPlace_CartPortNotFound(t *testing.T) {
	notFound := apperror.NotFound("x not found")
	cases := []struct {
		name     string
		cart     *qtyCart
		want     string
		discards int
	}{
		{"ensure not found", &qtyCart{ensureErr: notFound}, application.DesignErrUnavailable, 0},
		{"add: cart gone", &qtyCart{addErr: notFound, missing: true, ensureView: &extapi.CartView{ID: "cart-1", CustomerID: "c"}}, application.DesignErrUnavailable, 0},
		{"add: cart there, product row missing", &qtyCart{addErr: notFound, persisted: &extapi.CartView{ID: "cart-1"}, ensureView: &extapi.CartView{ID: "cart-1", CustomerID: "c"}}, application.DesignErrUnprocessable, 0},
		// The empty guest cart is read before it is discarded, so the discard does not make it look gone.
		{"add on empty guest cart: product row missing", &qtyCart{addErr: notFound, persisted: &extapi.CartView{ID: "cart-1"}}, application.DesignErrUnprocessable, 1},
		{"add on empty guest cart: discard fails too", &qtyCart{addErr: notFound, persisted: &extapi.CartView{ID: "cart-1"}, discardErr: errors.New("db down")}, application.DesignErrUnprocessable, 1},
	}
	for _, tc := range cases {
		p := New()
		p.host = &surface{cart: tc.cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
		_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
		var de *application.DesignError
		if !errors.As(err, &de) || de.Code != tc.want {
			t.Fatalf("%s: err=%v, want %s", tc.name, err, tc.want)
		}
		if tc.cart.discardCalls != tc.discards {
			t.Fatalf("%s: discards=%d, want %d", tc.name, tc.cart.discardCalls, tc.discards)
		}
	}
}

// The answer is decided by the re-read; its own failure and the refusal must reach the log.
func TestPlace_AddNotFoundClassificationIsLogged(t *testing.T) {
	var buf bytes.Buffer
	prev, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(prev); log.SetFlags(prevFlags) })
	customer := &extapi.CartView{ID: "cart-1", CustomerID: "c"}

	// Re-read fails for another reason: unavailable, and the cause carries both errors.
	cart := &qtyCart{addErr: apperror.NotFound("variant not found"), getErr: errors.New("db down"), ensureView: customer}
	p := New()
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	_, err := p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrUnavailable || !strings.Contains(err.Error(), "db down") || !strings.Contains(err.Error(), "variant not found") {
		t.Fatalf("err=%v", err)
	}

	// Cart still there: unprocessable, logged with the cart and the variant.
	cart = &qtyCart{addErr: apperror.NotFound("product for variant \"v\" not found"), persisted: customer, ensureView: customer}
	p.host = &surface{cart: cart, catalog: &slugCatalog{slugs: map[string]string{"v": customTeeSlug}}}
	_, err = p.Place(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "v", domain.Design{ID: "design-a", TeeColour: domain.TeeBlack})
	if !errors.As(err, &de) || de.Code != application.DesignErrUnprocessable {
		t.Fatalf("err=%v", err)
	}
	got := buf.String()
	for _, want := range []string{"metaldogs.cart.add_refused", "cart_id=cart-1", "variant_id=v", "product for variant"} {
		if !strings.Contains(got, want) {
			t.Fatalf("log %q lacks %q", got, want)
		}
	}
}
