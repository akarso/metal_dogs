package metaldogs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/akarso/shopanda/pkg/extapi"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/production"
)

func (p *Plugin) OrderSource() ports.OrderSource {
	if p == nil {
		return nil
	}
	return p.orderSource
}

func (p *Plugin) SetOrderSource(src ports.OrderSource) {
	if p != nil {
		p.orderSource = src
	}
}

func (p *Plugin) SetOrderLookup(lookup ports.OrderLookup) {
	if p != nil {
		p.orderLookup = lookup
	}
}

func (p *Plugin) SetAssetStore(store ports.AssetStore) {
	if p != nil {
		p.assets = store
	}
}

func (p *Plugin) RunOrderArtwork(ctx pluginsdk.CLIContext, args []string) error {
	if p == nil {
		return fmt.Errorf("%s: plugins.metaldogs.order_snapshot.enabled is false", CommandOrderArtwork)
	}
	return p.runOrderArtwork(ctx, args)
}

func SetOrderArtworkOutput(w io.Writer) {
	orderArtworkOutput = w
}

func (p *Plugin) SetProductionSpec(spec *production.Spec) {
	if p == nil {
		return
	}
	if spec == nil {
		p.productionSpec = nil
		return
	}
	copied := *spec
	p.productionSpec = &copied
}

func (p *Plugin) SetProductionFill(fn func(context.Context, string) error) {
	if p != nil {
		p.productionFill = fn
	}
}

func (p *Plugin) SetSnapshotClock(c ports.Clock) {
	if p != nil {
		p.snapshotClock = c
	}
}

// SetReconcileOutput captures metaldogs:snapshots reconcile lines. Nil restores stdout.
func SetReconcileOutput(w io.Writer) {
	reconcileOutput = w
}

// Host.Cart returns a bound port only for the SDK *cartPort, so a failing Get wraps the host instead of BindCartPort.
func (p *Plugin) FailCartGetForTest(err error) {
	if p == nil {
		return
	}
	if err == nil {
		err = errors.New("metaldogs: cart get failed")
	}
	p.host = cartGetErrorSurface{cartSurface: p.host, err: err}
}

func (p *Plugin) FailCatalogFindForTest(err error) {
	if p == nil {
		return
	}
	if err == nil {
		err = errors.New("metaldogs: catalog find failed")
	}
	p.host = catalogFindErrorSurface{cartSurface: p.host, err: err}
}

type cartGetErrorSurface struct {
	cartSurface
	err error
}

func (s cartGetErrorSurface) Cart() (pluginsdk.CartPort, bool) {
	return errCartPort{err: s.err}, true
}

type errCartPort struct{ err error }

func (p errCartPort) Get(context.Context, string, string) (*extapi.CartView, error) {
	return nil, p.err
}
func (errCartPort) AddItem(context.Context, string, string, string, int, pluginsdk.CartAddItemOpts) error {
	return nil
}
func (errCartPort) EnsureActive(context.Context, string, string) (*extapi.CartView, error) {
	return nil, nil
}
func (errCartPort) EnsureStorefrontCart(context.Context, http.ResponseWriter, *http.Request, string) (*extapi.CartView, error) {
	return nil, nil
}
func (errCartPort) DiscardEmptyGuestCart(context.Context, http.ResponseWriter, *http.Request, string) error {
	return nil
}
func (errCartPort) DeleteLineExtension(context.Context, string, string, string, string) error {
	return nil
}
func (errCartPort) UpsertLineExtension(context.Context, string, string, string, []pluginsdk.CartExtensionValue, string) error {
	return nil
}

type catalogFindErrorSurface struct {
	cartSurface
	err error
}

func (s catalogFindErrorSurface) Catalog() (pluginsdk.CatalogPort, bool) {
	inner, ok := s.cartSurface.Catalog()
	if !ok || inner == nil {
		return nil, false
	}
	return catalogFindError{CatalogPort: inner, err: s.err}, true
}

type catalogFindError struct {
	pluginsdk.CatalogPort
	err error
}

func (c catalogFindError) FindVariants(context.Context, []string) (map[string]*extapi.CatalogVariant, error) {
	return nil, c.err
}

// TextPoliciesForTest returns the blocked-words policy each text-checking service got
// at Init; ok is false when a service was not built (no DB).
func (p *Plugin) TextPoliciesForTest() (design, generate domain.TextPolicy, ok bool) {
	if p == nil || p.designs == nil || p.generate == nil {
		return domain.TextPolicy{}, domain.TextPolicy{}, false
	}
	return p.designs.TextPolicy, p.generate.TextPolicy, true
}
