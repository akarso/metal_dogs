package metaldogs

import (
	"fmt"

	"github.com/akarso/shopanda/pkg/extapi"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

const designIDFieldCode = ports.DesignIDFieldCode

// Same 8-4-4-4-12 hex shape as httpapi.looksLikeUUID.
const designIDPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

// designLabelMaxRunes bounds the label. Templates refuse a longer dog name (domain.MaxDogNameLength),
// so no shipped template reaches it; designLabel's cut is only a safeguard against an add failing on it.
const designLabelMaxRunes = domain.MaxDogNameLength

var designLabelPattern = fmt.Sprintf(`^.{1,%d}$`, designLabelMaxRunes)

// registerDesignLabelField registers the public cart-line label (S5). Only the plugin writes it.
func registerDesignLabelField(h pluginsdk.Host) error {
	return h.RegisterField(extapi.FieldDef{
		Code:        ports.DesignLabelFieldCode,
		Label:       "Projekt",
		Type:        extapi.FieldTypeString,
		Scope:       extapi.TargetCartItem,
		StorageMode: extapi.StorageSnapshot,
		Visibility:  extapi.VisibilityPublic,
		Access:      extapi.Access{PluginOnlyWrite: true},
		Validation:  extapi.Validation{Regex: designLabelPattern},
	})
}

func registerDesignIDField(h pluginsdk.Host) error {
	return h.RegisterField(extapi.FieldDef{
		Code:        designIDFieldCode,
		Label:       "Design ID",
		Type:        extapi.FieldTypeString,
		Scope:       extapi.TargetCartItem,
		StorageMode: extapi.StorageSnapshot,
		Visibility:  extapi.VisibilityPrivate,
		Access:      extapi.Access{PluginOnlyWrite: true},
		Validation:  extapi.Validation{Regex: designIDPattern},
	})
}
