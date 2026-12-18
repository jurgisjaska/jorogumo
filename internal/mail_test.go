package internal

import (
	"testing"

	"gopkg.in/gomail.v2"
)

func TestCreateDialer(t *testing.T) {
	tests := []struct {
		name     string
		input    *Mail
		expected *gomail.Dialer
	}{
		{
			name: "valid credentials",
			input: &Mail{
				Connection: &Connection{
					Hostname: "smtp.example.com",
					Port:     587,
					Username: "user@example.com",
					Password: "password123",
				},
			},
			expected: gomail.NewDialer("smtp.example.com", 587, "user@example.com", "password123"),
		},
		{
			name: "empty hostname",
			input: &Mail{
				Connection: &Connection{
					Hostname: "",
					Port:     587,
					Username: "user@example.com",
					Password: "password123",
				},
			},
			expected: gomail.NewDialer("", 587, "user@example.com", "password123"),
		},
		{
			name: "zero port",
			input: &Mail{
				Connection: &Connection{
					Hostname: "smtp.example.com",
					Port:     0,
					Username: "user@example.com",
					Password: "password123",
				},
			},
			expected: gomail.NewDialer("smtp.example.com", 0, "user@example.com", "password123"),
		},
		{
			name: "empty username",
			input: &Mail{
				Connection: &Connection{
					Hostname: "smtp.example.com",
					Port:     587,
					Username: "",
					Password: "password123",
				},
			},
			expected: gomail.NewDialer("smtp.example.com", 587, "", "password123"),
		},
		{
			name: "empty password",
			input: &Mail{
				Connection: &Connection{
					Hostname: "smtp.example.com",
					Port:     587,
					Username: "user@example.com",
					Password: "",
				},
			},
			expected: gomail.NewDialer("smtp.example.com", 587, "user@example.com", ""),
		},
		{
			name: "all fields empty or zero",
			input: &Mail{
				Connection: &Connection{
					Hostname: "",
					Port:     0,
					Username: "",
					Password: "",
				},
			},
			expected: gomail.NewDialer("", 0, "", ""),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := CreateDialer(tt.input)

			if actual.Host != tt.expected.Host ||
				actual.Port != tt.expected.Port ||
				actual.Username != tt.expected.Username ||
				actual.Password != tt.expected.Password {
				t.Errorf("CreateDialer() = %#v, want %#v", actual, tt.expected)
			}
		})
	}
}
