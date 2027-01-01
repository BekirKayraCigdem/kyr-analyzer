package incident

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

var t0 = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

type mem struct {
	anoms []store.Anomaly
	inc   []store.Incident
	puts  int
}

func (m *mem) Since(_ context.Context, from time.Time) ([]store.Incident, error) {
	return slices.Clone(m.inc), nil
}
func (m *mem) Get(_ context.Context, id string) (store.Incident, bool, error) {
	for _, x := range m.inc {
		if x.ID == id {
			return x, true, nil
		}
	}
	return store.Incident{}, false, nil
}
func (m *mem) LastNumber(context.Context) (uint32, error) {
	var n uint32
	for _, x := range m.inc {
		n = max(n, x.Number)
	}
	return n, nil
}
func (m *mem) Members(_ context.Context, ids []string) ([]store.Anomaly, error) {
	var out []store.Anomaly
	for _, a := range m.anoms {
		if slices.Contains(ids, a.ID) {
			out = append(out, a)
		}
	}
	return out, nil
}
func (m *mem) Recent(context.Context, time.Time) ([]store.Anomaly, error) {
	out := slices.Clone(m.anoms)
	slices.SortStableFunc(out, func(a, b store.Anomaly) int { return a.FirstSeen.Compare(b.FirstSeen) })
	return out, nil
}
func (m *mem) Put(_ context.Context, list ...store.Incident) error {
	for _, x := range list {
		m.puts++
		if i := slices.IndexFunc(m.inc, func(y store.Incident) bool { return y.ID == x.ID }); i >= 0 {
			m.inc[i] = x
		} else {
			m.inc = append(m.inc, x)
		}
	}
	return nil
}
func (m *mem) set(_ context.Context, id, status, note, by string) (store.Anomaly, error) {
	for i := range m.anoms {
		if m.anoms[i].ID == id {
			m.anoms[i].Status = status
			return m.anoms[i], nil
		}
	}
	return store.Anomaly{}, anomaly.ErrNotFound
}

// an h saat sonra başlayan bir bulgu üretir.
func (m *mem) an(kind, entity, sev, details string, h int) {
	at := t0.Add(time.Duration(h) * time.Hour)
	m.anoms = append(m.anoms, store.Anomaly{ID: fmt.Sprintf("a%d", len(m.anoms)+1), Kind: kind, Devid: "FG1", Entity: entity, Severity: sev, Status: anomaly.Open, Details: details, FirstSeen: at, LastSeen: at.Add(10 * time.Minute)})
}

func engine(m *mem) *Engine {
	return &Engine{Store: m, SetAnomaly: m.set, Now: func() time.Time { return t0.Add(48 * time.Hour) }}
}

func update(t *testing.T, e *Engine) {
	t.Helper()
	if err := e.Update(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Dışarıdan tarama → engellenmeyen saldırı → hedefin kendisinin davranışı tek zincirdir.
func TestChainBecomesOneIncident(t *testing.T) {
	m := &mem{}
	m.an(anomaly.PortScan, "8.8.8.8", anomaly.Medium, `{"target":"10.0.0.5"}`, 0)
	m.an(anomaly.ThreatPassed, "Log4Shell", anomaly.High, `{"source":"8.8.8.8","target":"10.0.0.5"}`, 1)
	m.an(anomaly.Beacon, "10.0.0.5", anomaly.Medium, `{"target":"9.9.9.9"}`, 5)
	m.an(anomaly.PortScan, "7.7.7.7", anomaly.High, `{"target":"10.0.0.5"}`, 2)  // aynı hedefe başka saldırgan
	m.an(anomaly.LogSpike, "", anomaly.High, `{}`, 2)                            // adresi yok
	m.an(anomaly.IntelInbound, "10.0.0.5", anomaly.Low, `{"peer":"6.6.6.6"}`, 2) // yayındaki sunucuya gelen
	m.an(anomaly.UploadSpike, "10.0.0.5", anomaly.High, `{}`, 5)                 //
	update(t, engine(m))
	if len(m.inc) != 1 {
		t.Fatalf("olaylar = %+v", m.inc)
	}
	x := m.inc[0]
	if !slices.Equal(x.Anomalies, []string{"a1", "a2", "a3", "a7"}) || x.Number != 1 || x.Status != New || x.Subject != "10.0.0.5" {
		t.Errorf("olay = %+v", x)
	}
	if x.Severity != anomaly.Critical { // yüksek + dört aşama
		t.Errorf("önem = %s", x.Severity)
	}
	if Type(x.Kinds) != Infection || !x.FirstSeen.Equal(t0) || !x.LastSeen.Equal(t0.Add(5*time.Hour+10*time.Minute)) {
		t.Errorf("tür = %s, %v - %v", Type(x.Kinds), x.FirstSeen, x.LastSeen)
	}
	// Değişiklik yoksa yazma da yok.
	n := m.puts
	update(t, engine(m))
	if m.puts != n {
		t.Error("değişmeyen olay yeniden yazıldı")
	}
}

func TestWorthy(t *testing.T) {
	for _, c := range []struct {
		name string
		fill func(*mem)
		want int
	}{
		{"tek yüksek bulgu", func(m *mem) { m.an(anomaly.PortScan, "10.0.0.1", anomaly.High, `{}`, 0) }, 0},
		{"tek kritik bulgu", func(m *mem) { m.an(anomaly.Compromised, "10.0.0.1", anomaly.Critical, `{}`, 0) }, 1},
		{"aynı tür iki kez", func(m *mem) {
			m.an(anomaly.PortScan, "10.0.0.1", anomaly.High, `{}`, 0)
			m.an(anomaly.PortScan, "10.0.0.1", anomaly.High, `{}`, 9)
		}, 0},
		{"iki düşük bulgu", func(m *mem) {
			m.an(anomaly.IntelContact, "10.0.0.1", anomaly.Low, `{}`, 0)
			m.an(anomaly.HostSweep, "10.0.0.1", anomaly.Low, `{}`, 0)
		}, 0},
		{"araya üç günden çok girdi", func(m *mem) {
			m.an(anomaly.PortScan, "10.0.0.1", anomaly.High, `{}`, -100)
			m.an(anomaly.UploadSpike, "10.0.0.1", anomaly.High, `{}`, 0)
		}, 0},
		{"kullanıcıyla bağ", func(m *mem) {
			m.an(anomaly.BruteForce, "8.8.8.8", anomaly.Critical, `{"users":"root, Admin","success":true}`, 0)
			m.an(anomaly.ConfigChange, "system.admin", anomaly.Medium, `{"users":"admin"}`, 2)
		}, 1},
		{"başarısız denemedeki ad bağ değil", func(m *mem) {
			m.an(anomaly.BruteForce, "8.8.8.8", anomaly.High, `{"users":"admin","success":false}`, 0)
			m.an(anomaly.ConfigChange, "system.admin", anomaly.Medium, `{"users":"admin"}`, 2)
		}, 0},
		{"parola saldırısından giren hesap", func(m *mem) {
			m.an(anomaly.PasswordSpray, "vpn", anomaly.Critical, `{"entered":"Ayse","peer":"8.8.8.8","success":true}`, 0)
			m.an(anomaly.ConfigChange, "system.admin", anomaly.Medium, `{"users":"ayse"}`, 2)
		}, 1},
		{"girişsiz parola saldırısı", func(m *mem) {
			m.an(anomaly.PasswordSpray, "vpn", anomaly.High, `{"users":"ayse","success":false}`, 0)
			m.an(anomaly.ConfigChange, "system.admin", anomaly.Medium, `{"users":"ayse"}`, 2)
		}, 0},
		{"yanlış alarm sayılmaz", func(m *mem) {
			m.an(anomaly.Compromised, "10.0.0.1", anomaly.Critical, `{}`, 0)
			m.anoms[0].Status = anomaly.Dismissed
		}, 0},
	} {
		m := &mem{}
		c.fill(m)
		update(t, engine(m))
		if len(m.inc) != c.want {
			t.Errorf("%s: %d olay, beklenen %d", c.name, len(m.inc), c.want)
		}
	}
}

// Ele geçirilen cihaza saldıran ilgisiz adresler olaya eklenmez.
func TestOtherAttackersStayOut(t *testing.T) {
	m := &mem{}
	m.an(anomaly.ThreatPassed, "x", anomaly.High, `{"source":"8.8.8.8","target":"10.0.0.5"}`, 0)
	m.an(anomaly.Lateral, "10.0.0.5", anomaly.High, `{}`, 2)
	m.an(anomaly.ThreatPassed, "y", anomaly.High, `{"source":"7.7.7.7","target":"10.0.0.5"}`, 3)
	e := engine(m)
	update(t, e)
	m.an(anomaly.ThreatPassed, "z", anomaly.High, `{"source":"6.6.6.6","target":"10.0.0.5"}`, 4)
	update(t, e)
	if len(m.inc) != 1 || !slices.Equal(m.inc[0].Anomalies, []string{"a1", "a2"}) {
		t.Fatalf("olaylar = %+v", m.inc)
	}
}

// Sonradan gelen bağlayıcı bulgu iki kümeyi birleştirir.
func TestClusterMerges(t *testing.T) {
	m := &mem{}
	m.an(anomaly.PortScan, "10.0.0.1", anomaly.Medium, `{}`, 0)
	m.an(anomaly.UploadSpike, "10.0.0.2", anomaly.High, `{}`, 1)
	m.an(anomaly.Compromised, "10.0.0.1", anomaly.High, `{}`, 2)
	m.an(anomaly.Beacon, "10.0.0.1", anomaly.High, `{"target":"9.9.9.9"}`, 3)
	m.an(anomaly.IntelContact, "10.0.0.2", anomaly.High, `{"peer":"9.9.9.9"}`, 4)
	update(t, engine(m))
	if len(m.inc) != 1 || len(m.inc[0].Anomalies) != 5 {
		t.Fatalf("olaylar = %+v", m.inc)
	}
}

func TestLifecycle(t *testing.T) {
	ctx := context.Background()
	m := &mem{}
	e := engine(m)
	m.an(anomaly.PortScan, "10.0.0.1", anomaly.Medium, `{}`, 0)
	m.an(anomaly.HostSweep, "10.0.0.1", anomaly.Medium, `{}`, 0)
	update(t, e)
	id := m.inc[0].ID
	ali := "ali"
	x, err := e.Apply(ctx, id, Change{Status: Investigating, Assignee: &ali, Note: " bakıyorum "}, "admin")
	if err != nil || x.Assignee != "ali" || len(x.History) != 4 || x.History[2].Text != "bakıyorum" || x.History[3].By != "admin" {
		t.Fatalf("işlem = %+v %v", x, err)
	}
	if x, _ = e.Apply(ctx, id, Change{Assignee: &ali}, "admin"); len(x.History) != 4 {
		t.Error("değişmeyen sorumlu geçmişe yazıldı")
	}
	// Bağlı yeni bulgu olaya katılır.
	m.an(anomaly.UploadSpike, "10.0.0.1", anomaly.Medium, `{}`, 3)
	update(t, e)
	if len(m.inc) != 1 || len(m.inc[0].Anomalies) != 3 || m.inc[0].Status != Investigating {
		t.Fatalf("katılım = %+v", m.inc)
	}
	// Kapanınca süren bulgular "inceleniyor" olur ve yeni olay açmaz.
	if _, err = e.Apply(ctx, id, Change{Status: Closed, Resolution: Handled}, "admin"); err != nil {
		t.Fatal(err)
	}
	if m.anoms[0].Status != anomaly.Ack {
		t.Errorf("bulgu = %s", m.anoms[0].Status)
	}
	update(t, e)
	if len(m.inc) != 1 || m.inc[0].Status != Closed {
		t.Fatalf("kapalı olay = %+v", m.inc)
	}
	// Kötüleşen bulgu olayı yeniden açar.
	m.anoms[2].Severity, m.anoms[2].Status = anomaly.Critical, anomaly.Open
	update(t, e)
	if x = m.inc[0]; x.Status != New || x.Resolution != "" || x.Severity != anomaly.Critical || x.History[len(x.History)-1].Kind != StepReopened {
		t.Fatalf("yeniden açılan = %+v", x)
	}
	// Yanlış alarm bulguları susturur; elle yeniden açmak geri alır ve olay açık kalır.
	if _, err = e.Apply(ctx, id, Change{Status: Closed, Resolution: FalsePositive}, "admin"); err != nil || m.anoms[2].Status != anomaly.Dismissed {
		t.Fatalf("yanlış alarm = %+v %v", m.anoms, err)
	}
	if _, err = e.Apply(ctx, id, Change{Status: New}, "admin"); err != nil || m.anoms[2].Status != anomaly.Open {
		t.Fatalf("geri alma = %+v %v", m.anoms, err)
	}
	update(t, e)
	if m.inc[0].Status != New {
		t.Error("elle açılan olay kendiliğinden kapandı")
	}
	// Bütün bulguları tek tek yanlış alarm sayılan olay kapanır.
	for i := range m.anoms {
		m.anoms[i].Status = anomaly.Dismissed
	}
	update(t, e)
	if m.inc[0].Status != Closed || m.inc[0].Resolution != FalsePositive {
		t.Errorf("olay = %+v", m.inc[0])
	}
	if _, err = e.Apply(ctx, "yok", Change{Note: "x"}, "admin"); err != ErrNotFound {
		t.Errorf("hata = %v", err)
	}
}

// Kapanan olaydan sonra aynı adreste başlayan bulgular yeni olaydır; numara artar.
func TestNewIncidentAfterClose(t *testing.T) {
	m := &mem{}
	e := engine(m)
	m.an(anomaly.Compromised, "10.0.0.1", anomaly.Critical, `{}`, 0)
	update(t, e)
	if _, err := e.Apply(context.Background(), m.inc[0].ID, Change{Status: Closed, Resolution: Handled}, "a"); err != nil {
		t.Fatal(err)
	}
	m.an(anomaly.Compromised, "10.0.0.1", anomaly.Critical, `{}`, 20)
	update(t, e)
	if len(m.inc) != 2 || m.inc[1].Number != 2 || !slices.Equal(m.inc[1].Anomalies, []string{"a2"}) {
		t.Fatalf("olaylar = %+v", m.inc)
	}
}

// Kimsenin bakmadığı orta önemdeki olay sessiz kalınca kapanır; yüksek, sürmekte olan ya da dokunulmuş olay kapanmaz.
func TestQuietIncidentCloses(t *testing.T) {
	for name, c := range map[string]struct {
		sev   string
		after time.Duration
		prep  func(*mem)
		quiet bool
	}{
		"sessiz":    {anomaly.Medium, 80 * time.Hour, nil, true},
		"henüz":     {anomaly.Medium, 70 * time.Hour, nil, false},
		"yüksek":    {anomaly.High, 80 * time.Hour, nil, false},
		"süren":     {anomaly.Medium, 80 * time.Hour, func(m *mem) { m.anoms[0].Status = anomaly.Open }, false},
		"incelenen": {anomaly.Medium, 80 * time.Hour, func(m *mem) { m.inc[0].Status = Investigating }, false},
		"atanan":    {anomaly.Medium, 80 * time.Hour, func(m *mem) { m.inc[0].Assignee = "ali" }, false},
		"not yazılı": {anomaly.Medium, 80 * time.Hour, func(m *mem) {
			m.inc[0].History = append(m.inc[0].History, store.IncidentStep{By: "ali", Kind: StepNote})
		}, false},
		"eski": {anomaly.Medium, 9 * 24 * time.Hour, func(m *mem) { m.anoms = nil }, true}, // bulgular artık okunmuyor
	} {
		m := &mem{}
		m.an(anomaly.PortScan, "10.0.0.5", c.sev, `{"target":"10.0.0.9"}`, 0)
		m.an(anomaly.UploadSpike, "10.0.0.5", anomaly.Medium, `{}`, 1)
		e := engine(m)
		update(t, e)
		if len(m.inc) != 1 {
			t.Fatalf("%s: %+v", name, m.inc)
		}
		for i := range m.anoms {
			m.anoms[i].Status = anomaly.Resolved
		}
		if c.prep != nil {
			c.prep(m)
		}
		last := m.inc[0].LastSeen
		e.Now = func() time.Time { return last.Add(c.after) }
		update(t, e)
		if x := m.inc[0]; (x.Status == Closed && x.Resolution == Quiet) != c.quiet {
			t.Errorf("%s: %+v", name, x)
		}
		n := m.puts
		update(t, e)
		if m.puts != n {
			t.Errorf("%s: değişmeyen olay yeniden yazıldı", name)
		}
	}
}

func TestPrevious(t *testing.T) {
	x := store.Incident{ID: "x", Actors: []string{"10.0.0.5", "user:ali"}}
	all := []store.Incident{x, {ID: "a", Actors: []string{"10.0.0.5"}, LastSeen: t0}, {ID: "b", Actors: []string{"user:ali"}, LastSeen: t0.Add(time.Hour)}, {ID: "c", Actors: []string{"10.0.0.6"}}}
	if got := Previous(x, all, 10); len(got) != 2 || got[0].ID != "b" || got[1].ID != "a" {
		t.Errorf("%+v", got)
	}
	if got := Previous(x, all, 1); len(got) != 1 {
		t.Errorf("sınır: %+v", got)
	}
}
