package validation

import (
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

// StructValidator adapts go-playground/validator/v10 to Fiber v3's fiber.StructValidator interface.
type StructValidator struct {
	validate *validator.Validate
}

// NewStructValidator constructs a StructValidator configured to report JSON tag names on field errors.
func NewStructValidator() *StructValidator {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return fld.Name
		}
		return name
	})
	return &StructValidator{validate: v}
}

// Validate validates struct fields using go-playground/validator/v10 tags.
func (s *StructValidator) Validate(out any) error {
	return s.validate.Struct(out)
}
