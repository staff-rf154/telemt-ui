package telemtconfig

import (
	"encoding/json"

	"github.com/staff-rf154/telemt-ui/internal/store"
)

// StoreParams converts the generated schema into storage rows.
func StoreParams() []store.SchemaParam {
	out := make([]store.SchemaParam, 0, len(Params))
	for _, p := range Params {
		enumJSON := ""
		if len(p.EnumValues) > 0 {
			if raw, err := json.Marshal(p.EnumValues); err == nil {
				enumJSON = string(raw)
			}
		}
		dependsJSON := ""
		if len(p.DependsOn) > 0 {
			if raw, err := json.Marshal(p.DependsOn); err == nil {
				dependsJSON = string(raw)
			}
		}
		defaultJSON := "null"
		if len(p.Default) > 0 {
			defaultJSON = string(p.Default)
		}
		out = append(out, store.SchemaParam{
			Key: p.Key, LabelRU: p.LabelRU, DescriptionRU: p.DescriptionRU,
			GroupRU: p.GroupRU, Type: string(p.Type), DefaultJSON: defaultJSON,
			Min: p.Min, Max: p.Max, Step: p.Step, EnumJSON: enumJSON,
			Advanced: p.Advanced, RequiresRestart: p.RequiresRestart,
			Dangerous: p.Dangerous, DependsOnJSON: dependsJSON,
			Deprecated: p.Deprecated, Editable: p.Editable,
		})
	}
	return out
}
