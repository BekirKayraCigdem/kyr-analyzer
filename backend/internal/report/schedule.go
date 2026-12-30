package report

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/alerts"
)

const (
	maxSchedules  = 10
	maxSchedName  = 80
	maxSchedQuery = 2000
	maxRecipients = 20
	retryEvery    = 15 * time.Minute
	staleAfter    = 24 * time.Hour // kaçırılan gönderim bu süreden sonra denenmez
	buildTimeout  = 2 * time.Minute
)

// Schedule düzenli gönderilen rapordur. Query, zaman aralığı taşımayan rapor parametreleridir
// (süzgeçler, sections, rows, lang, title).
type Schedule struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Every    string   `json:"every"`   // daily | weekly | monthly
	Hour     int      `json:"hour"`    // 0-23, sunucunun cihaz saat diliminde
	Weekday  int      `json:"weekday"` // 1 (pazartesi) - 7; yalnız weekly
	Day      int      `json:"day"`     // 1-28; yalnız monthly
	Query    string   `json:"query"`
	To       []string `json:"to"` // boşsa e-posta kanalının alıcıları
	Enabled  bool     `json:"enabled"`
	Created  int64    `json:"created"`
	LastRun  int64    `json:"last_run"` // son başarılı gönderim (ms)
	LastTry  int64    `json:"last_try"` // son deneme (ms)
	LastErr  string   `json:"last_error"`
	CreateBy string   `json:"created_by"`
}

// Hatalar API katmanında duruma eşlenir.
var (
	ErrNoSchedule = errors.New("schedule not found")
	ErrFull       = fmt.Errorf("at most %d schedules are allowed", maxSchedules)
	ErrNoEmail    = errors.New("email channel is not configured")
	// ErrMail posta sunucusunun gönderimi reddetmesidir.
	ErrMail = errors.New("report could not be sent")
)

// Validate alanları denetler ve Query'yi kanonikleştirir. Hata iletileri kullanıcıya gösterilir.
func (s *Schedule) Validate() error {
	s.Name = strings.TrimSpace(s.Name)
	if n := utf8.RuneCountInString(s.Name); n < 1 || n > maxSchedName {
		return fmt.Errorf("name must be 1-%d characters", maxSchedName)
	}
	if s.Hour < 0 || s.Hour > 23 {
		return errors.New("hour must be 0-23")
	}
	switch s.Every {
	case "daily":
	case "weekly":
		if s.Weekday < 1 || s.Weekday > 7 {
			return errors.New("weekday must be 1-7")
		}
	case "monthly":
		if s.Day < 1 || s.Day > 28 {
			return errors.New("day must be 1-28")
		}
	default:
		return errors.New("every must be daily, weekly or monthly")
	}
	if len(s.Query) > maxSchedQuery {
		return errors.New("query is too long")
	}
	v, err := url.ParseQuery(s.Query)
	if err != nil {
		return errors.New("query is not a valid query string")
	}
	for _, k := range []string{"from", "to", "range", "download", "limit", "cursor", "columns"} {
		v.Del(k)
	}
	if _, err := ParseSpec(v, time.Now()); err != nil {
		return errors.New("invalid query: a filter or report option is not valid")
	}
	s.Query = v.Encode()
	if len(s.To) > maxRecipients {
		return fmt.Errorf("at most %d recipients are allowed", maxRecipients)
	}
	if s.To == nil {
		s.To = []string{}
	}
	return alerts.ValidateRecipients(s.To)
}

// due now anından önceki (ya da ona eşit) son planlı anı verir.
func (s Schedule) due(now time.Time, loc *time.Location) time.Time {
	n := now.In(loc)
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, s.Hour, 0, 0, 0, loc) }
	switch s.Every {
	case "weekly":
		back := (int(n.Weekday()+6)%7 + 1 - s.Weekday + 7) % 7
		t := at(n.Year(), n.Month(), n.Day()-back)
		if t.After(n) {
			t = at(n.Year(), n.Month(), n.Day()-back-7)
		}
		return t
	case "monthly":
		t := at(n.Year(), n.Month(), s.Day)
		if t.After(n) {
			t = at(n.Year(), n.Month()-1, s.Day)
		}
		return t
	}
	t := at(n.Year(), n.Month(), n.Day())
	if t.After(n) {
		t = at(n.Year(), n.Month(), n.Day()-1)
	}
	return t
}

// span planlı ana ait rapor aralığıdır: önceki tam gün, son 7 tam gün ya da önceki takvim ayı.
func (s Schedule) span(at time.Time) (from, to time.Time) {
	y, m, d := at.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, at.Location())
	switch s.Every {
	case "weekly":
		return day.AddDate(0, 0, -7), day
	case "monthly":
		first := time.Date(y, m, 1, 0, 0, 0, 0, at.Location())
		return first.AddDate(0, -1, 0), first
	}
	return day.AddDate(0, 0, -1), day
}

// Mailer PDF'i e-posta eki olarak gönderir; boş to, kanalın kendi alıcılarıdır.
type Mailer func(ctx context.Context, to []string, subject, text, fileName string, pdf []byte) error

// Service rapor üretir ve zamanlanmış raporları gönderir. Planlar Path'teki JSON dosyasındadır.
type Service struct {
	Src  Source
	Path string
	Loc  *time.Location
	Now  func() time.Time
	Log  *slog.Logger
	Mail Mailer

	mu    sync.Mutex // dosya oku-değiştir-yaz
	Extra Extra

	once sync.Once
	sem  chan struct{}
}

// ErrBusy aynı anda çok fazla rapor üretiliyor demektir.
var ErrBusy = errors.New("too many reports are being generated, try again shortly")

const parallel = 2

// acquire rapor üretimi için yer ayırır. wait false ise boş yer yokken ErrBusy döner.
func (s *Service) acquire(ctx context.Context, wait bool) (release func(), err error) {
	s.once.Do(func() { s.sem = make(chan struct{}, parallel) })
	if wait {
		select {
		case s.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	} else {
		select {
		case s.sem <- struct{}{}:
		default:
			return nil, ErrBusy
		}
	}
	return func() { <-s.sem }, nil
}

// Build raporu üretir. wait false ise boş yer yokken ErrBusy döner.
func (s *Service) Build(ctx context.Context, sp Spec, user string, wait bool) ([]byte, error) {
	release, err := s.acquire(ctx, wait)
	if err != nil {
		return nil, err
	}
	defer release()
	d, err := Collect(ctx, s.Src, s.Extra, sp, s.Now(), s.Loc, user)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := Render(&b, d); err != nil {
		return nil, fmt.Errorf("pdf: %w", err)
	}
	return b.Bytes(), nil
}

// FileName indirilen dosyanın adıdır.
func (s *Service) FileName(sp Spec) string {
	f := func(t time.Time) string { return t.In(s.Loc).Format("20060102") }
	return "kyr-rapor-" + f(sp.Filter.From) + "-" + f(sp.Filter.To.Add(-time.Millisecond)) + ".pdf"
}

func (s *Service) load() ([]Schedule, error) {
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return []Schedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Schedule{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("report schedules corrupt: %w", err)
	}
	return out, nil
}

func (s *Service) save(list []Schedule) error {
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.Path), "reports-*.tmp") // 0600
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), s.Path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// List planları verir.
func (s *Service) List() ([]Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Create doğrulanmış planı ekler.
func (s *Service) Create(x Schedule, user string) (Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return x, err
	}
	if len(list) >= maxSchedules {
		return x, ErrFull
	}
	id := make([]byte, 6)
	if _, err := rand.Read(id); err != nil {
		return x, err
	}
	x.ID, x.CreateBy, x.Created = hex.EncodeToString(id), user, s.Now().UnixMilli()
	x.LastRun, x.LastTry, x.LastErr = 0, 0, ""
	return x, s.save(append(list, x))
}

// edit id'li planı fn ile değiştirir; fn false dönerse planı siler.
func (s *Service) edit(id string, fn func(*Schedule) bool) (Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Schedule{}, err
	}
	i := slices.IndexFunc(list, func(x Schedule) bool { return x.ID == id })
	if i < 0 {
		return Schedule{}, ErrNoSchedule
	}
	keep := fn(&list[i])
	x := list[i]
	if !keep {
		list = slices.Delete(list, i, i+1)
	}
	return x, s.save(list)
}

// Update kullanıcının düzenleyebildiği alanları değiştirir. Created yenilenir: saat geriye alınınca
// geçmişte kalan plan hemen gönderilmez.
func (s *Service) Update(x Schedule) (Schedule, error) {
	return s.edit(x.ID, func(o *Schedule) bool {
		x.CreateBy, x.LastRun, x.LastTry, x.LastErr = o.CreateBy, o.LastRun, o.LastTry, o.LastErr
		x.Created = s.Now().UnixMilli()
		*o = x
		return true
	})
}

// Delete planı siler.
func (s *Service) Delete(id string) error {
	_, err := s.edit(id, func(*Schedule) bool { return false })
	return err
}

// Send planın raporunu at anı için üretip gönderir ve sonucu kaydeder.
func (s *Service) Send(ctx context.Context, id string, at time.Time) error {
	list, err := s.List()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(x Schedule) bool { return x.ID == id })
	if i < 0 {
		return ErrNoSchedule
	}
	err = s.send(ctx, list[i], at.In(s.Loc))
	now := s.Now().UnixMilli()
	_, uerr := s.edit(id, func(o *Schedule) bool {
		o.LastTry, o.LastErr = now, ""
		if err != nil {
			o.LastErr = err.Error()
		} else {
			o.LastRun = now
		}
		return true
	})
	if errors.Is(uerr, ErrNoSchedule) { // gönderim sürerken silindi
		uerr = nil
	}
	return errors.Join(err, uerr)
}

func (s *Service) send(ctx context.Context, x Schedule, at time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	v, err := url.ParseQuery(x.Query)
	if err != nil {
		return err
	}
	from, to := x.span(at)
	v.Set("from", fmt.Sprint(from.UnixMilli()))
	v.Set("to", fmt.Sprint(to.UnixMilli()))
	sp, err := ParseSpec(v, s.Now())
	if err != nil {
		return err
	}
	if sp.Title == "" {
		sp.Title = x.Name
	}
	b, err := s.Build(ctx, sp, x.CreateBy, true)
	if err != nil {
		return err
	}
	l := langOf(sp.Lang)
	period := l.date(from) + " – " + l.date(to)
	body := [2]string{"Raporunuz ektedir.\nDönem: ", "Your report is attached.\nPeriod: "}[l] + period
	if err := s.Mail(ctx, x.To, x.Name, body, s.FileName(sp), b); err != nil {
		if errors.Is(err, ErrNoEmail) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrMail, err)
	}
	return nil
}

// Run her dakika zamanı gelen planları gönderir.
func (s *Service) Run(ctx context.Context, ready func() bool) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ready() {
				s.tick(ctx)
			}
		}
	}
}

func (s *Service) tick(ctx context.Context) {
	list, err := s.List()
	if err != nil {
		s.Log.Warn("rapor planları okunamadı", "err", err)
		return
	}
	now := s.Now()
	for _, x := range list {
		at := x.due(now, s.Loc)
		if !x.Enabled || at.UnixMilli() <= max(x.LastRun, x.Created) || now.Sub(at) > staleAfter ||
			now.Sub(time.UnixMilli(x.LastTry)) < retryEvery {
			continue
		}
		if err := s.Send(ctx, x.ID, at); err != nil {
			s.Log.Warn("zamanlanmış rapor gönderilemedi", "id", x.ID, "err", err)
		}
	}
}
