package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var clock = func() time.Time { return time.Date(2027, 3, 25, 10, 0, 0, 0, time.UTC) }

func newServer(t *testing.T, path string) *Server {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui, clock)
}

func call(t *testing.T, s *Server, method, target string, body any, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func must(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func TestEndToEndAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	s := newServer(t, path)
	e := must(t, call(t, s, "PUT", "/api/establishment", map[string]any{"name": "Unit 2", "country": "IN", "authority": "EIC", "approvalNo": "1234", "markets": []string{"EU"}, "categories": []string{"Crustaceans"}, "validTo": "2027-11-11"}))
	must(t, call(t, s, "PUT", "/api/requirement", map[string]any{"destination": "EU", "category": "Crustaceans", "tests": []map[string]any{{"name": "Antibiotics", "maxAgeDays": 15, "turnaroundDays": 5}}, "source": "letter", "checkedOn": "2027-02-01", "confirmed": true}))

	bad := call(t, s, "PUT", "/api/consignment", map[string]any{"ref": "X1", "establishmentId": e["id"], "destination": "EU", "category": "Crustaceans", "netKg": "1,00,00", "packagesText": "10", "shipmentDate": "2027-03-20"})
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "1,00,00") {
		t.Fatalf("malformed weight accepted or not echoed: %d %s", bad.Code, bad.Body.String())
	}
	c := must(t, call(t, s, "PUT", "/api/consignment", map[string]any{"ref": "X1", "establishmentId": e["id"], "destination": "EU", "category": "Crustaceans", "netKg": "10,000", "packagesText": "1,000", "invoiceNo": "INV-9", "shipmentDate": "2027-03-20"}))
	id := c["consignment"].(map[string]any)["id"].(string)
	if g := c["consignment"].(map[string]any)["netGrams"].(float64); g != 10_000_000 {
		t.Fatalf("netGrams %v", g)
	}
	app := call(t, s, "GET", "/api/application?id="+id+"&download=1", nil)
	if !strings.HasPrefix(app.Body.String(), "DRAFT") || !strings.Contains(app.Header().Get("Content-Disposition"), "hc-application-"+id+".txt") {
		t.Fatalf("application: %s / %s", app.Header().Get("Content-Disposition"), app.Body.String()[:40])
	}
	must(t, call(t, s, "POST", "/api/result", map[string]any{"consignmentId": id, "test": "Antibiotics", "sampledOn": "2027-03-10", "reportOn": "2027-03-14", "lab": "EIA", "labOk": true, "reportNo": "R1", "reportRef": "inv 9", "outcome": "pass"}))
	v := must(t, call(t, s, "GET", "/api/verdict?id="+id, nil))
	if v["ready"] != true {
		t.Fatalf("not ready: %v", v["findings"])
	}
	cert := must(t, call(t, s, "POST", "/api/certificate", map[string]any{"consignmentId": id, "certNo": "HC-1", "authority": "EIC", "issuedOn": "2027-03-19", "docKind": "shipping-bill", "docNo": "SB 55", "netKg": "10000", "packagesText": "1000"}))
	if p := cert["problems"].([]any); len(p) != 0 {
		t.Fatalf("problems on a clean certificate: %v", p)
	}

	// restart: everything is read back from the file
	s2 := newServer(t, path)
	st := must(t, call(t, s2, "GET", "/api/state", nil))
	if len(st["consignments"].([]any)) != 1 || len(st["certificates"].([]any)) != 1 || st["today"] != "2027-03-25" {
		t.Fatalf("state after restart: %v", st)
	}
	l := must(t, call(t, s2, "GET", "/api/lookup?doc=sb55", nil))
	if len(l["matches"].([]any)) != 1 {
		t.Fatalf("lookup after restart: %v", l)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}
}

func TestCrossOriginWriteRefused(t *testing.T) {
	s := newServer(t, filepath.Join(t.TempDir(), "b.json"))
	rec := call(t, s, "PUT", "/api/settings", map[string]any{"renewalLeadDays": 1, "applicationLeadDays": 1}, "Origin", "http://evil.example")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin write: %d", rec.Code)
	}
}

func TestUnknownSelectionAndFieldsRefused(t *testing.T) {
	s := newServer(t, filepath.Join(t.TempDir(), "b.json"))
	if rec := call(t, s, "PUT", "/api/establishment", map[string]any{"name": "U", "country": "IN", "authority": "— choose —", "approvalNo": "1"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("placeholder authority accepted: %d", rec.Code)
	}
	if rec := call(t, s, "PUT", "/api/establishment", map[string]any{"name": "U", "country": "IN", "authority": "EIC", "approvalNo": "1", "bogus": 1}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field accepted: %d", rec.Code)
	}
	if rec := call(t, s, "GET", "/api/verdict?id=C99", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing consignment: %d", rec.Code)
	}
}

func TestDamagedDataFileRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"empty": "", "cut": `{"version":1,"establishments":[{"id"`, "other": `{}`} {
		path := filepath.Join(dir, name+".json")
		os.WriteFile(path, []byte(body), 0o600)
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as a book", name)
		}
	}
}

func TestFailedSaveLeavesMemoryUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "b.json")
	s := newServer(t, path)
	os.WriteFile(filepath.Join(dir, "sub"), []byte("a file where the folder should be"), 0o600)
	rec := call(t, s, "PUT", "/api/establishment", map[string]any{"name": "U", "country": "IN", "authority": "EIC", "approvalNo": "1"})
	if rec.Code == http.StatusOK {
		t.Fatal("save into an impossible path reported success")
	}
	st := must(t, call(t, s, "GET", "/api/state", nil))
	if len(st["establishments"].([]any)) != 0 {
		t.Fatal("memory changed although the save failed")
	}
}
