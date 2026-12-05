package salesingest

import (
	"errors"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

type validationError struct{ Issue rawsales.ValidationIssue }

func (e *validationError) Error() string { return e.Issue.Code }
func (e *validationError) Unwrap() error { return ErrBatch }
func invalid(code, field string) error {
	return &validationError{rawsales.ValidationIssue{Code: code, Field: field}}
}
func validationIssue(err error, part, row int) *rawsales.ValidationIssue {
	issue := rawsales.ValidationIssue{Code: "row_profile", Field: "row", Part: part, Row: row}
	var v *validationError
	if errors.As(err, &v) {
		issue = v.Issue
		if part > 0 {
			issue.Part = part
		}
		if row > 0 {
			issue.Row = row
		}
	}
	return &issue
}
