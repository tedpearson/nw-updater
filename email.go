package main

import (
	"fmt"
	"html"

	"gopkg.in/gomail.v2"

	"github.com/tedpearson/nw-updater/v2/crypto"
)

type EmailConfig struct {
	Host              string
	Port              int
	EncryptedPassword string `yaml:"encrypted_password"`
	From              string
	To                string
}

//goland:noinspection GoUnhandledErrorResult
func Email(ec EmailConfig, d crypto.OpenSslDecryptor, e error) error {
	fmt.Printf("Error, sending email: %s\n", e)
	m := gomail.NewMessage()
	m.SetHeader("From", fmt.Sprintf("nw-updater <%s>", ec.From))
	m.SetHeader("To", ec.To)
	m.SetHeader("Subject", "nw-updater error")
	m.SetBody("text/html", fmt.Sprintf("<p><b>nw-updater had errors:</b></p>\n<p>%s</p>\n", html.EscapeString(e.Error())))
	dialer := gomail.NewDialer(ec.Host, ec.Port, ec.From, d.Decrypt(ec.EncryptedPassword))
	return dialer.DialAndSend(m)
}
