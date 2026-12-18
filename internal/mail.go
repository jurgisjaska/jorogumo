package internal

import (
	"gopkg.in/gomail.v2"
)

// CreateDialer initializes and returns a new SMTP dialer configured with the given mail connection settings.
func CreateDialer(c *Mail) *gomail.Dialer {
	return gomail.NewDialer(c.Connection.Hostname, c.Connection.Port, c.Connection.Username, c.Connection.Password)
}
