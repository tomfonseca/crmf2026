package rawprotocol

import (
	"bytes"
	"encoding/json"
	"time"
)

type CaptureAuthorization struct {
	Identity
	SourceStore int32  `json:"source_store"`
	Day         string `json:"day"`
	Track       string `json:"track"`
	Connector   string `json:"connector"`
}

func DecodeCapture(data []byte) (CaptureAuthorization, error) {
	var a CaptureAuthorization
	if len(data) > 4096 || json.Unmarshal(data, &a) != nil || !a.Identity.Valid() || a.SourceStore <= 0 || a.Connector != "linxbig-sold-map-v1" || (a.Track != "hot" && a.Track != "cold") {
		return a, ErrInvalid
	}
	d, e := time.Parse("2006-01-02", a.Day)
	if e != nil || d.Year() < 2000 || d.Year() > 2100 {
		return a, ErrInvalid
	}
	// Closed canonical machine projection: duplicate/unknown/case variants fail.
	canonical, e := json.Marshal(a)
	if e != nil || !bytes.Equal(bytes.TrimSpace(data), canonical) {
		return a, ErrInvalid
	}
	return a, nil
}
