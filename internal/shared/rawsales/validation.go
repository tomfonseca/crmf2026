package rawsales

import "regexp"

var validationCode = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
var validationField = regexp.MustCompile(`^[a-z_,]{1,80}$`)

// ValidationIssue contains positions and closed rule identifiers only, never
// source values, movement IDs, SQL, file paths or driver error messages.
// Row is one-based within Part; zero means a batch/generation-level check.
func (v ValidationIssue) Valid() bool {
	return validationCode.MatchString(v.Code) && validationField.MatchString(v.Field) && v.Row >= 0 && v.Row <= 5000 && v.Part >= 0 && v.Part <= 100000
}

type ValidationIssue struct {
	Code  string `json:"code"`
	Field string `json:"field"`
	Row   int    `json:"row"`
	Part  int    `json:"part"`
}
