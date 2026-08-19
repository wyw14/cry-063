package service

import "github.com/go-playground/validator/v10"

func NewValidator() *validator.Validate {
	v := validator.New()
	_ = v.RegisterValidation("audience", func(fl validator.FieldLevel) bool { return fl.Field().String() != "" })
	return v
}
