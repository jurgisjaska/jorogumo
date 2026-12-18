package api

import (
	"testing"

	"github.com/go-playground/validator/v10"
)

type TestStruct struct {
	Name  string `validate:"required"`
	Email string `validate:"required,email"`
	Age   int    `validate:"gte=18,lte=65"`
}

func TestValidator_Validate(t *testing.T) {
	v := &Validator{Validator: validator.New()}

	tests := []struct {
		name    string
		input   any
		wantErr bool
	}{
		{
			name: "valid struct",
			input: TestStruct{
				Name:  "John Doe",
				Email: "john.doe@example.com",
				Age:   30,
			},
			wantErr: false,
		},
		{
			name: "missing required field",
			input: TestStruct{
				Email: "john.doe@example.com",
				Age:   30,
			},
			wantErr: true,
		},
		{
			name: "invalid email",
			input: TestStruct{
				Name:  "John Doe",
				Email: "invalid-email",
				Age:   30,
			},
			wantErr: true,
		},
		{
			name: "age below minimum",
			input: TestStruct{
				Name:  "John Doe",
				Email: "john.doe@example.com",
				Age:   17,
			},
			wantErr: true,
		},
		{
			name: "age above maximum",
			input: TestStruct{
				Name:  "John Doe",
				Email: "john.doe@example.com",
				Age:   70,
			},
			wantErr: true,
		},
		{
			name:    "empty input",
			input:   struct{}{},
			wantErr: false,
		},
		{
			name:    "unexpected type",
			input:   12345,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
