// Package invitemail submits account invitations to an explicitly configured SMTP relay.
package invitemail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Mailer interface {
	SendInvitation(ctx context.Context, recipient, invitePath string) error
}

type Config struct {
	Address, From, Username, Password, TLSMode string
}

type sender struct {
	config    Config
	publicURL string
	tlsConfig *tls.Config
}

func validMailbox(value string) bool {
	if strings.ContainsAny(value, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value
}

// New returns nil when SMTP is unconfigured. A partially configured relay fails
// startup before any credentials or invitation links can be transmitted.
func New(cfg Config, publicURL string) (Mailer, error) {
	if cfg == (Config{}) {
		return nil, nil
	}
	host, port, err := net.SplitHostPort(cfg.Address)
	n, portErr := strconv.Atoi(port)
	if err != nil || host == "" || strings.ContainsAny(host, "/@\r\n\t ") || portErr != nil || n < 1 || n > 65535 {
		return nil, errors.New("PP_SMTP_ADDR must be a host:port")
	}
	if !validMailbox(cfg.From) {
		return nil, errors.New("PP_SMTP_FROM must be a plain email address")
	}
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, errors.New("PP_SMTP_USERNAME and PP_SMTP_PASSWORD must be set together")
	}
	if cfg.TLSMode == "" {
		cfg.TLSMode = "starttls"
		if n == 465 {
			cfg.TLSMode = "implicit"
		}
	}
	if cfg.TLSMode != "starttls" && cfg.TLSMode != "implicit" {
		return nil, errors.New("PP_SMTP_TLS must be starttls or implicit")
	}
	base, err := parseBase(publicURL)
	if err != nil {
		return nil, err
	}
	if base.Scheme == "http" && base.Hostname() != "localhost" && !net.ParseIP(base.Hostname()).IsLoopback() {
		return nil, errors.New("invitation email requires an HTTPS PP_PUBLIC_URL or a loopback development URL")
	}
	return &sender{config: cfg, publicURL: publicURL, tlsConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}, nil
}

func parseBase(publicURL string) (*url.URL, error) {
	base, err := url.Parse(publicURL)
	if err != nil || base.Hostname() == "" || (base.Scheme != "https" && base.Scheme != "http") ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return nil, errors.New("invitations require PP_PUBLIC_URL to be an absolute HTTP(S) base URL")
	}
	return base, nil
}

// InviteURL constructs a link under the configured CMS base path without
// deriving an origin from request headers. Tokens stay in the URL fragment.
func InviteURL(publicURL, invitePath string) (string, error) {
	base, err := parseBase(publicURL)
	if err != nil {
		return "", err
	}
	token, ok := strings.CutPrefix(invitePath, "/invite#token=")
	if !ok || token == "" || strings.Trim(token, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-") != "" {
		return "", errors.New("invalid invitation link")
	}
	link := base.JoinPath("invite")
	link.Fragment = "token=" + token
	return link.String(), nil
}

func (s *sender) SendInvitation(ctx context.Context, recipient, invitePath string) error {
	if !validMailbox(recipient) {
		return errors.New("invalid invitation recipient")
	}
	link, err := InviteURL(s.publicURL, invitePath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", s.config.Address)
	if err != nil {
		return errors.New("cannot reach invitation SMTP relay")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return errors.New("cannot set SMTP deadline")
	}
	var stream net.Conn = conn
	if s.config.TLSMode == "implicit" {
		stream = tls.Client(conn, s.tlsConfig)
	}
	client, err := smtp.NewClient(stream, s.tlsConfig.ServerName)
	if err != nil {
		return errors.New("SMTP relay unavailable")
	}
	defer client.Close()
	if s.config.TLSMode == "starttls" {
		ok, _ := client.Extension("STARTTLS")
		if !ok || client.StartTLS(s.tlsConfig) != nil {
			return errors.New("SMTP relay requires a verified TLS connection")
		}
	}
	if s.config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.config.Username, s.config.Password, s.tlsConfig.ServerName)); err != nil {
			return errors.New("SMTP authentication failed")
		}
	}
	if err := client.Mail(s.config.From); err != nil {
		return errors.New("SMTP sender rejected")
	}
	if err := client.Rcpt(recipient); err != nil {
		return errors.New("SMTP recipient rejected")
	}
	body, err := client.Data()
	if err != nil {
		return errors.New("SMTP relay refused invitation")
	}
	_, err = fmt.Fprintf(body,
		"From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: Your PocketPress invitation\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nYou have been invited to PocketPress. Open this link to create your account.\r\n\r\n%s\r\n",
		(&mail.Address{Name: "PocketPress", Address: s.config.From}).String(), (&mail.Address{Address: recipient}).String(), time.Now().UTC().Format(time.RFC1123Z), link)
	if err != nil || body.Close() != nil {
		return errors.New("SMTP delivery was not confirmed")
	}
	// DATA acceptance confirms submission even if the connection then drops.
	_ = client.Quit()
	return nil
}
