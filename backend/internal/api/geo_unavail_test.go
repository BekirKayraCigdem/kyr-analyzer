package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2"
)

func TestFail_GeoDictionaryMissing(t *testing.T) {
	missing := fmt.Errorf("log sorgusu: %w", &clickhouse.Exception{Code: 36, Message: "Dictionary (`geo_country_dict`) not found: In scope SELECT ..."})
	other := &clickhouse.Exception{Code: 36, Message: "Dictionary (`other_dict`) not found"}
	otherCode := &clickhouse.Exception{Code: 60, Message: "Dictionary (`geo_asn_dict`) not found"}
	s := &server{Options: Options{Log: slog.Default()}}
	for _, c := range []struct {
		err  error
		want int
	}{{missing, 503}, {other, 500}, {otherCode, 500}} {
		w := httptest.NewRecorder()
		s.fail(w, httptest.NewRequest(http.MethodGet, "/x", nil), c.err)
		if w.Code != c.want {
			t.Errorf("%v: status = %d, want %d", c.err, w.Code, c.want)
		}
		if c.want == 503 && w.Body.String() != "{\"error\":\"IP veritabanı hazır değil\"}" {
			t.Errorf("body = %q", w.Body.String())
		}
	}
}
