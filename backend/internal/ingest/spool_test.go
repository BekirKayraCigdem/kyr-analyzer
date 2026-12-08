package ingest

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func mkMsg(s string) model.Message {
	return model.Message{Data: []byte(s), Source: netip.MustParseAddr("10.0.0.1"),
		Received: time.Unix(1700000000, 123).UTC(), Transport: "udp"}
}

func TestSpool_WriteOldestRemove(t *testing.T) {
	sp, err := OpenSpool(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	a := []model.Message{mkMsg("a1\x00\xff"), mkMsg("a2")}
	b := []model.Message{mkMsg("b1")}
	if err := sp.Write(a); err != nil {
		t.Fatal(err)
	}
	if err := sp.Write(b); err != nil {
		t.Fatal(err)
	}
	path, got, ok, err := sp.Oldest()
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(got) != 2 || !bytes.Equal(got[0].Data, a[0].Data) || !got[0].Received.Equal(a[0].Received) ||
		got[0].Source != a[0].Source || got[1].Transport != "udp" {
		t.Fatalf("mismatch: %+v", got)
	}
	if err := sp.Remove(path); err != nil {
		t.Fatal(err)
	}
	_, got, ok, _ = sp.Oldest()
	if !ok || len(got) != 1 || string(got[0].Data) != "b1" {
		t.Fatalf("second: %+v", got)
	}
}

func TestSpool_Full(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 1024)
	err := sp.Write([]model.Message{mkMsg(string(make([]byte, 2048)))})
	if !errors.Is(err, ErrSpoolFull) {
		t.Fatalf("err=%v", err)
	}
	if sp.Size() != 0 {
		t.Fatalf("size=%d", sp.Size())
	}
}

func TestSpool_SurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	sp, _ := OpenSpool(dir, 1<<20)
	if err := sp.Write([]model.Message{mkMsg("x")}); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "123.jsonl.tmp")
	if err := os.WriteFile(stale, []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	sp2, err := OpenSpool(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("tmp kalıntısı silinmedi")
	}
	_, got, ok, _ := sp2.Oldest()
	if !ok || string(got[0].Data) != "x" || sp2.Size() != sp.Size() {
		t.Fatalf("got=%+v size=%d/%d", got, sp2.Size(), sp.Size())
	}
}

func TestSpool_CorruptSkipped(t *testing.T) {
	dir := t.TempDir()
	sp, _ := OpenSpool(dir, 1<<20)
	bad := filepath.Join(dir, "00000000000000000001.jsonl")
	if err := os.WriteFile(bad, []byte("{not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sp2, _ := OpenSpool(dir, 1<<20)
	_ = sp
	if err := sp2.Write([]model.Message{mkMsg("ok")}); err != nil {
		t.Fatal(err)
	}
	_, got, ok, err := sp2.Oldest()
	if err != nil || !ok || string(got[0].Data) != "ok" {
		t.Fatalf("got=%+v ok=%v err=%v", got, ok, err)
	}
	if _, err := os.Stat(bad + ".corrupt"); err != nil {
		t.Fatal("corrupt yeniden adlandırılmadı")
	}
}

func TestSpool_ReadErrorIsNotCorrupt(t *testing.T) {
	_, err := readFile(filepath.Join(t.TempDir(), "yok.jsonl"))
	var ce *corruptError
	if err == nil || errors.As(err, &ce) {
		t.Fatalf("err=%v", err)
	}
}

func TestSpool_SeedsLastFromExisting(t *testing.T) {
	dir := t.TempDir()
	future := time.Now().UnixNano() + int64(time.Hour)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%020d.jsonl", future)), []byte("{\"Data\":\"eA==\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sp, _ := OpenSpool(dir, 1<<20)
	if err := sp.Write([]model.Message{mkMsg("y")}); err != nil {
		t.Fatal(err)
	}
	_, got, _, _ := sp.Oldest()
	if string(got[0].Data) != "x" {
		t.Fatalf("sıra bozuldu: %q", got[0].Data)
	}
}

func TestSpool_Permissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	if err := os.MkdirAll(dir, 0o755); err != nil { // mevcut, geniş izinli dizin daraltılmalı
		t.Fatal(err)
	}
	sp, err := OpenSpool(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := sp.Write([]model.Message{mkMsg("x")}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("dizin izni %v, 0700 bekleniyordu", fi.Mode().Perm())
	}
	path, _, ok, err := sp.Oldest()
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	fi, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("dosya izni %v, 0600 bekleniyordu", fi.Mode().Perm())
	}
}
