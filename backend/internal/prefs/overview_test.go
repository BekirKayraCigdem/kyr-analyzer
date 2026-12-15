package prefs

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const defaultLayout = `{"v":1,"widgets":[
{"id":"kpis","type":"kpis","w":12},
{"id":"events","type":"events","w":12},
{"id":"t1","type":"top","w":6,"title":"Kaynak IP (trafik)","opts":{"dim":"srcip","metric":"bytes","limit":10}},
{"id":"t2","type":"top","w":6,"title":"Hedef IP (trafik)","opts":{"dim":"dstip","metric":"bytes","limit":10}},
{"id":"t3","type":"top","w":6,"title":"Uygulama","opts":{"dim":"app","metric":"logs","limit":10}},
{"id":"t4","type":"top","w":6,"title":"Hedef ülke","opts":{"dim":"dstcountry","metric":"logs","limit":10}},
{"id":"actions","type":"actions","w":6}]}`

func wrap(widget string) string { return `{"v":1,"widgets":[` + widget + `]}` }

func TestValidateOverview(t *testing.T) {
	many := func(n int) string {
		ws := make([]string, n)
		for i := range ws {
			ws[i] = fmt.Sprintf(`{"id":"w%d","type":"kpis","w":12}`, i)
		}
		return wrap(strings.Join(ws, ","))
	}
	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"varsayılan düzen", defaultLayout, true},
		{"boş widget listesi", `{"v":1,"widgets":[]}`, true},
		{"opts yok", wrap(`{"id":"a","type":"top","w":4}`), true},
		{"boş opts", wrap(`{"id":"a","type":"kpis","w":4,"opts":{}}`), true},
		{"recent limit 20", wrap(`{"id":"a","type":"recent","w":6,"opts":{"limit":20}}`), true},
		{"threats signature", wrap(`{"id":"a","type":"threats","w":6,"opts":{"dim":"signature","limit":5}}`), true},
		{"30 widget", many(30), true},
		{"60 rune başlık", wrap(`{"id":"a","type":"kpis","w":4,"title":"` + strings.Repeat("ş", 60) + `"}`), true},
		{"geçersiz JSON", `{"v":1,`, false},
		{"JSON sonrası çöp", `{"v":1,"widgets":[]}x`, false},
		{"nesne değil", `[]`, false},
		{"bilinmeyen üst anahtar", `{"v":1,"widgets":[],"x":1}`, false},
		{"widgets yok", `{"v":1}`, false},
		{"v=2", `{"v":2,"widgets":[]}`, false},
		{"31 widget", many(31), false},
		{"yinelenen id", wrap(`{"id":"a","type":"kpis","w":4},{"id":"a","type":"events","w":4}`), false},
		{"id boşluklu", wrap(`{"id":"a b","type":"kpis","w":4}`), false},
		{"id 33 karakter", wrap(`{"id":"` + strings.Repeat("a", 33) + `","type":"kpis","w":4}`), false},
		{"id boş", wrap(`{"id":"","type":"kpis","w":4}`), false},
		{"bilinmeyen tür", wrap(`{"id":"a","type":"x","w":4}`), false},
		{"w=5", wrap(`{"id":"a","type":"kpis","w":5}`), false},
		{"w yok", wrap(`{"id":"a","type":"kpis"}`), false},
		{"61 rune başlık", wrap(`{"id":"a","type":"kpis","w":4,"title":"` + strings.Repeat("ş", 61) + `"}`), false},
		{"top dim=raw", wrap(`{"id":"a","type":"top","w":6,"opts":{"dim":"raw"}}`), false},
		{"top limit=7", wrap(`{"id":"a","type":"top","w":6,"opts":{"limit":7}}`), false},
		{"top metric=x", wrap(`{"id":"a","type":"top","w":6,"opts":{"metric":"x"}}`), false},
		{"top limit metin", wrap(`{"id":"a","type":"top","w":6,"opts":{"limit":"10"}}`), false},
		{"top bilinmeyen opt", wrap(`{"id":"a","type":"top","w":6,"opts":{"foo":1}}`), false},
		{"threats metric", wrap(`{"id":"a","type":"threats","w":6,"opts":{"metric":"logs"}}`), false},
		{"recent limit 5", wrap(`{"id":"a","type":"recent","w":6,"opts":{"limit":5}}`), false},
		{"recent dim", wrap(`{"id":"a","type":"recent","w":6,"opts":{"dim":"srcip"}}`), false},
		{"kpis opts dim", wrap(`{"id":"a","type":"kpis","w":12,"opts":{"dim":"srcip"}}`), false},
		{"widget fazla anahtar", wrap(`{"id":"a","type":"kpis","w":4,"x":1}`), false},
		{"büyük harfli anahtar", wrap(`{"id":"a","Type":"kpis","w":4}`), false},
		{"widget nesne değil", `{"v":1,"widgets":[1]}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateOverview([]byte(c.in))
			if c.ok {
				if err != nil {
					t.Fatalf("geçerli bekleniyordu: %v", err)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Msg == "" {
				t.Fatalf("*ValidationError bekleniyordu, gelen: %v", err)
			}
		})
	}
}
