package invitemail

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestConfigurationAndInviteURL(t *testing.T) {
	if mailer, err := New(Config{}, ""); mailer != nil || err != nil {
		t.Fatalf("optional mailer: %v %v", mailer, err)
	}
	cfg := Config{Address: "smtp.example.test:587", From: "invites@example.test"}
	for _, base := range []string{"", "http://public.example", "https://user:pw@example.test", "https://example.test?q=1", "https://example.test/#z"} {
		if _, err := New(cfg, base); err == nil {
			t.Fatalf("accepted invalid public base")
		}
	}
	for _, contents := range []Config{
		{From: cfg.From}, {Address: cfg.Address}, {Address: cfg.Address, From: "name@example.test\r\nCc: second@example.test"},
		{Address: cfg.Address, From: cfg.From, Username: "user"}, {Address: cfg.Address, From: cfg.From, TLSMode: "plain"},
	} {
		if _, err := New(contents, "https://cms.example.test"); err == nil {
			t.Fatal("accepted incomplete or invalid SMTP config")
		}
	}
	link, err := InviteURL("https://cms.example.test/sub/", "/invite#token=a_B-C")
	if err != nil || link != "https://cms.example.test/sub/invite#token=a_B-C" {
		t.Fatalf("link = %q, err = %v", link, err)
	}
	if _, err := InviteURL("https://cms.example.test", "//untrusted.test/invite#token=x"); err == nil {
		t.Fatal("accepted cross-origin path")
	}
}

func TestTLSRelayReceivesInvitation(t *testing.T) {
	// The httptest certificate covers loopback and is trusted only by this test.
	certServer := httptest.NewTLSServer(nil)
	cert := certServer.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(certServer.Certificate())
	certServer.Close()
	for _, mode := range []string{"starttls", "implicit"} {
		t.Run(mode, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			result := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					result <- err
					return
				}
				defer conn.Close()
				result <- receiveTestMessage(conn, cert, mode)
			}()
			mailer, err := New(Config{Address: listener.Addr().String(), TLSMode: mode, From: "invite@example.test", Username: "relay-user", Password: "relay-password"}, "https://cms.example.test")
			if err != nil {
				t.Fatal(err)
			}
			mailer.(*sender).tlsConfig.RootCAs = roots
			if err := mailer.SendInvitation(context.Background(), "editor@example.test", "/invite#token=test-token"); err != nil {
				t.Fatal(err)
			}
			if err := <-result; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func receiveTestMessage(conn net.Conn, cert tls.Certificate, mode string) error {
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	config := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	if mode == "implicit" {
		conn = tls.Server(conn, config)
	}
	reader := bufio.NewReader(conn)
	io.WriteString(conn, "220 test SMTP\r\n")
	expect := func(prefix, reply string) error {
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, prefix) {
			return fmt.Errorf("expected %s", prefix)
		}
		_, err = io.WriteString(conn, reply)
		return err
	}
	if mode == "starttls" {
		if err := expect("EHLO ", "250-test\r\n250 STARTTLS\r\n"); err != nil {
			return err
		}
		if err := expect("STARTTLS", "220 ready\r\n"); err != nil {
			return err
		}
		conn = tls.Server(conn, config)
		reader = bufio.NewReader(conn)
	}
	for _, step := range [][2]string{
		{"EHLO ", "250-test\r\n250 AUTH PLAIN\r\n"},
		{"AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00relay-user\x00relay-password")) + "\r\n", "235 authenticated\r\n"},
		{"MAIL FROM:<invite@example.test>", "250 ok\r\n"},
		{"RCPT TO:<editor@example.test>", "250 ok\r\n"},
		{"DATA", "354 go\r\n"},
	} {
		if err := expect(step[0], step[1]); err != nil {
			return err
		}
	}
	var message strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		if line == ".\r\n" {
			break
		}
		message.WriteString(line)
	}
	if !strings.Contains(message.String(), "\r\nhttps://cms.example.test/invite#token=test-token\r\n") {
		return fmt.Errorf("missing trusted invitation URL")
	}
	io.WriteString(conn, "250 queued\r\n")
	return expect("QUIT", "221 bye\r\n")
}

func TestRelayFailureReturnsWithoutSendingInvitation(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- ""
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		io.WriteString(conn, "220 test\r\n")
		reader := bufio.NewReader(conn)
		reader.ReadString('\n')
		io.WriteString(conn, "250 no TLS\r\n")
		data, _ := io.ReadAll(reader)
		done <- string(data)
	}()
	mailer, err := New(Config{Address: listener.Addr().String(), From: "invite@example.test", Username: "test", Password: "private"}, "https://cms.example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err := mailer.SendInvitation(context.Background(), "bad\r\nCc: second@example.test", "/invite#token=test-token"); err == nil {
		t.Fatal("accepted an invalid recipient")
	}
	if err := mailer.SendInvitation(context.Background(), "guest@example.test", "/invite#token=test-token"); err == nil {
		t.Fatal("accepted cleartext relay")
	}
	if data := <-done; data != "" {
		t.Fatal("sender continued on an unencrypted connection")
	}
}
