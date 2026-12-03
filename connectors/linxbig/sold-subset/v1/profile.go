// Package candidate exposes the existing public source declaration to the
// prototype processor. It does not add mapping rules or enable collection.
package candidate

import (
	_ "embed"
	"encoding/json"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

//go:embed profile.yaml
var profile []byte

func Metadata() (soldcore.SourceMetadata, error) {
	var p struct{ Source soldcore.SourceMetadata }
	e := json.Unmarshal(profile, &p)
	return p.Source, e
}
