package report

import (
	"errors"
	"time"

	"github.com/trustabl/shadow-ai/schema"
)

// JSON returns the report as canonical JSON of its sorted copy, with no
// trailing newline. The same findings always give the same bytes.
func JSON(r *schema.Report) ([]byte, error) {
	if r == nil {
		return nil, errors.New("report: no report to write")
	}
	return Sorted(r).Canonical()
}

// JSONV1 returns the report in the form a version 1 reader takes, as
// canonical JSON, with a refusal for each thing left out. Refusal indexes
// point into the observations of the sorted copy. When the whole report is
// refused the bytes are nil and the error names the refused field, never its
// value.
func JSONV1(r *schema.Report, now time.Time) ([]byte, []schema.Refusal, error) {
	if r == nil {
		return nil, nil, errors.New("report: no report to write")
	}
	form, refused := schema.V1Form(Sorted(r), now)
	if form == nil {
		msg := "report: the version 1 form was refused"
		if len(refused) > 0 {
			msg += ": " + refused[0].Text()
		}
		return nil, refused, errors.New(msg)
	}
	b, err := form.Canonical()
	if err != nil {
		return nil, refused, err
	}
	return b, refused, nil
}
