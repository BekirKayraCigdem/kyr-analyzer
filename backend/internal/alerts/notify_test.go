package alerts

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTelegram_Send(t *testing.T) {
	var path string
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = r.ParseForm()
		form = r.PostForm
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	n := NewTelegram(srv.URL, "123:SECRET", "-100", srv.Client())
	if err := n.Send(context.Background(), "hello 🔴"); err != nil {
		t.Fatal(err)
	}
	if path != "/bot123:SECRET/sendMessage" || form.Get("chat_id") != "-100" || form.Get("text") != "hello 🔴" {
		t.Errorf("path=%q form=%v", path, form)
	}
}

func TestTelegram_ErrorRedactsToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom "+r.URL.Path, 500)
	}))
	defer srv.Close()
	err := NewTelegram(srv.URL, "123:SECRET", "1", srv.Client()).Send(context.Background(), "x")
	if err == nil || strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v", err)
	}
	// Bağlantı hatasında url.Error token içerir; redakte edilmeli.
	srv.Close()
	err = NewTelegram(srv.URL, "123:SECRET", "1", &http.Client{Timeout: time.Second}).Send(context.Background(), "x")
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("conn err = %v", err)
	}
}

func TestRedact(t *testing.T) {
	if Redact(nil, "a") != nil {
		t.Error("nil")
	}
	got := Redact(errors.New("x pw1 y pw1 z"), "pw1", "").Error()
	if got != "x *** y *** z" {
		t.Errorf("got %q", got)
	}
}

// fakeSMTP en küçük düz (TLS'siz) SMTP sunucusudur; alınan DATA'yı döndürür.
func fakeSMTP(t *testing.T) (addr string, got chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	got = make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		r := bufio.NewReader(c)
		w := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
		w("220 fake ESMTP")
		var rcpts []string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			up := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(up, "EHLO"), strings.HasPrefix(up, "HELO"):
				w("250 fake")
			case strings.HasPrefix(up, "MAIL"):
				w("250 ok")
			case strings.HasPrefix(up, "RCPT"):
				rcpts = append(rcpts, strings.TrimSpace(line))
				w("250 ok")
			case up == "DATA":
				w("354 go")
				var sb strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
					sb.WriteString(l)
				}
				w("250 queued")
				got <- strings.Join(rcpts, "|") + "\n" + sb.String()
			case up == "QUIT":
				w("221 bye")
				return
			default:
				w("500 what")
			}
		}
	}()
	return ln.Addr().String(), got
}

func TestEmail_PlainSend(t *testing.T) {
	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	p, _ := net.LookupPort("tcp", port)
	n := NewEmail(Email{Enabled: true, Host: host, Port: p, From: "kyr@example.test", To: []string{"a@example.test", "b@example.test"}, TLS: "none"})
	if err := n.Send(context.Background(), "🔴 FIRING · Collector is down\nNo heartbeat."); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-got:
		for _, w := range []string{"a@example.test", "b@example.test", "From: kyr@example.test", "Subject:", "Collector is down", "No heartbeat."} {
			if !strings.Contains(s, w) {
				t.Errorf("DATA %q içermiyor:\n%s", w, s)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DATA gelmedi")
	}
}

func TestEmail_ConnectError(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	host, port, _ := net.SplitHostPort(addr)
	p, _ := net.LookupPort("tcp", port)
	err := NewEmail(Email{Host: host, Port: p, From: "a", To: []string{"b"}, TLS: "none", Password: "hunter2"}).Send(context.Background(), "x")
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("err = %v", err)
	}
}

func TestBuildMessage_MessageIDAndAddressParsing(t *testing.T) {
	msg := buildMessage(Email{From: "kyr@example.test", To: []string{"a@example.test"}}, "x")
	if !strings.Contains(msg, "Message-ID: <") || !strings.Contains(msg, "@example.test>\r\n") {
		t.Fatalf("Message-ID eksik: %q", msg)
	}
	c := Defaults()
	c.Email = Email{Enabled: true, Host: "h", Port: 25, TLS: "none", From: "not an address", To: []string{"a@example.test"}}
	if err := c.Validate(); err == nil {
		t.Fatal("geçersiz From reddedilmeli")
	}
	c.Email.From = `KYR <kyr@example.test>`
	c.Email.To = []string{"bad"}
	if err := c.Validate(); err == nil {
		t.Fatal("geçersiz To reddedilmeli")
	}
	c.Email.To = []string{"a@example.test"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRedact_KeepsErrorChain(t *testing.T) {
	err := Redact(fmt.Errorf("x hunter2: %w", context.Canceled), "hunter2")
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("zincir korunmalı, sır temizlenmeli: %v", err)
	}
}
