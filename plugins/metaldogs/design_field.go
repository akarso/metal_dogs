package metaldogs

import (
	"github.com/akarso/shopanda/pkg/extapi"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

const designIDFieldCode = ports.DesignIDFieldCode

// Same 8-4-4-4-12 hex shape as httpapi.looksLikeUUID.
const designIDPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

// designLabelMaxRunes bounds the label. Templates cap the dog name themselves (16 at most today);
// designLabel cuts a longer one to this length.
const designLabelMaxRunes = 40

const designLabelPattern = `^.{1,40}$`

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
