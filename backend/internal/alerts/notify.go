package alerts

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Notifier bir kanala düz metin mesaj gönderir.
type Notifier interface {
	Send(ctx context.Context, text string) error
}

// Redact hata metnindeki gizli değerleri *** ile değiştirir.
func Redact(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, s := range secrets {
		if s != "" {
			msg = strings.ReplaceAll(msg, s, "***")
			msg = strings.ReplaceAll(msg, url.QueryEscape(s), "***")
		}
	}
	return &redacted{msg: msg, err: err}
}

// redacted gizli değerleri temizlenmiş metni taşır; errors.Is/As için zinciri korur.
type redacted struct {
	msg string
	err error
}

func (r *redacted) Error() string { return r.msg }
func (r *redacted) Unwrap() error { return r.err }

type telegram struct {
	base, token, chat string
	hc                *http.Client
}

// NewTelegram Telegram bildiricisi kurar; baseURL testte değiştirilebilir
// (üretimde https://api.telegram.org).
func NewTelegram(baseURL, token, chatID string, hc *http.Client) Notifier {
	if hc == nil {
		hc = &http.Client{}
	}
	return &telegram{base: strings.TrimRight(baseURL, "/"), token: token, chat: chatID, hc: hc}
}

func (t *telegram) Send(ctx context.Context, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	form := url.Values{"chat_id": {t.chat}, "text": {text}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/bot"+t.token+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return Redact(err, t.token)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.hc.Do(req)
	if err != nil {
		return Redact(fmt.Errorf("telegram: %w", err), t.token)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode/100 != 2 {
		return Redact(fmt.Errorf("telegram: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), t.token)
	}
	return nil
}

type email struct{ cfg Email }

// NewEmail SMTP bildiricisi kurar (tls: starttls | tls | none).
func NewEmail(cfg Email) Notifier { return &email{cfg: cfg} }

func (e *email) Send(ctx context.Context, text string) error {
	err := e.send(ctx, 15*time.Second, func(c Email) string { return buildMessage(c, text) })
	return Redact(err, e.cfg.Password)
}

// SendFile metni ve tek bir PDF ekini e-postayla gönderir.
func SendFile(ctx context.Context, cfg Email, subject, text, fileName string, pdf []byte) error {
	e := &email{cfg: cfg}
	err := e.send(ctx, 60*time.Second, func(c Email) string { return buildFileMessage(c, subject, text, fileName, pdf) })
	return Redact(err, cfg.Password)
}

func (e *email) send(ctx context.Context, timeout time.Duration, build func(Email) string) error {
	c := e.cfg
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	d := net.Dialer{}
	var conn net.Conn
	var err error
	if c.TLS == "tls" {
		td := tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}}
		conn, err = td.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp connect: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	defer cl.Close()
	if c.TLS == "starttls" {
		if err := cl.StartTLS(&tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	from, hdrFrom := c.From, c.From
	if a, err := mail.ParseAddress(c.From); err == nil {
		from, hdrFrom = a.Address, header(a)
	}
	if err := cl.Mail(from); err != nil {
		return fmt.Errorf("smtp from: %w", err)
	}
	hdrTo := make([]string, 0, len(c.To))
	for _, to := range c.To {
		rcpt, h := to, to
		if a, err := mail.ParseAddress(to); err == nil {
			rcpt, h = a.Address, header(a)
		}
		hdrTo = append(hdrTo, h)
		if err := cl.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp rcpt: %w", err)
		}
	}
	w, err := cl.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := io.WriteString(w, build(c.withHeaders(hdrFrom, hdrTo))); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	_ = cl.Quit() // mesaj kabul edildi; QUIT hatası gönderimi başarısız saymaz
	return nil
}

func (c Email) withHeaders(from string, to []string) Email {
	c.From, c.To = from, to
	return c
}

// messageID gönderen alanın etki alanıyla benzersiz bir Message-ID üretir.
func messageID(from string) string {
	domain := "kyr-analyzer.local"
	if a, err := mail.ParseAddress(from); err == nil {
		if i := strings.LastIndexByte(a.Address, '@'); i >= 0 && i+1 < len(a.Address) {
			domain = a.Address[i+1:]
		}
	}
	var r [8]byte
	_, _ = rand.Read(r[:])
	return fmt.Sprintf("<%d.%x@%s>", time.Now().UnixNano(), r, domain)
}

// writeHeaders iletinin ortak başlıklarını yazar.
func writeHeaders(b *strings.Builder, c Email, subject string) {
	subject = strings.NewReplacer("\r", "", "\n", "").Replace(subject)
	b.WriteString("From: " + c.From + "\r\n")
	b.WriteString("To: " + strings.Join(c.To, ", ") + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", "[kyr-analyzer] "+subject) + "\r\n")
	b.WriteString("Message-ID: " + messageID(c.From) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
}

// buildFileMessage metin + PDF eki içeren multipart/mixed ileti kurar. fileName ASCII olmalıdır.
func buildFileMessage(c Email, subject, text, fileName string, pdf []byte) string {
	var r [12]byte
	_, _ = rand.Read(r[:])
	bound := fmt.Sprintf("kyr-%x", r)
	var b strings.Builder
	writeHeaders(&b, c, subject)
	b.WriteString("Content-Type: multipart/mixed; boundary=\"" + bound + "\"\r\n\r\n--" + bound + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	writeBase64(&b, []byte(strings.ReplaceAll(text, "\n", "\r\n")))
	b.WriteString("--" + bound + "\r\nContent-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=\"" + fileName + "\"\r\n\r\n")
	writeBase64(&b, pdf)
	b.WriteString("--" + bound + "--\r\n")
	return b.String()
}

func writeBase64(b *strings.Builder, data []byte) {
	s := base64.StdEncoding.EncodeToString(data)
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s + "\r\n")
}

func buildMessage(c Email, text string) string {
	subject, _, _ := strings.Cut(text, "\n")
	var b strings.Builder
	writeHeaders(&b, c, subject)
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n"))
	b.WriteString("\r\n")
	return b.String()
}

// header görünen ad yoksa yalın adresi, varsa kodlanmış "Ad <adres>" biçimini verir.
func header(a *mail.Address) string {
	if a.Name == "" {
		return a.Address
	}
	return a.String()
}
