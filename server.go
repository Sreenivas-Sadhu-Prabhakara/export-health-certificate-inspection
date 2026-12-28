package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/export-health-certificate-inspection/internal/hc"
)

const maxBodyBytes = 1 << 20

// Server wires the local interface and the JSON API over one Store. Every
// rule lives in package hc; this file only reads requests and writes answers.
type Server struct {
	store *Store
	ui    fs.FS
	now   func() time.Time
	mux   *http.ServeMux
}

// NewServer builds the router. now is the clock, so "today" is taken at the
// moment of each request rather than when the page was opened.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, now: now, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.state)
	s.mux.HandleFunc("GET /api/verdict", s.verdict)
	s.mux.HandleFunc("GET /api/application", s.application)
	s.mux.HandleFunc("GET /api/lookup", s.lookup)
	s.mux.HandleFunc("PUT /api/establishment", s.putEstablishment)
	s.mux.HandleFunc("DELETE /api/establishment", s.deleteEstablishment)
	s.mux.HandleFunc("PUT /api/requirement", s.putRequirement)
	s.mux.HandleFunc("DELETE /api/requirement", s.deleteRequirement)
	s.mux.HandleFunc("POST /api/preset", s.addPreset)
	s.mux.HandleFunc("PUT /api/consignment", s.putConsignment)
	s.mux.HandleFunc("DELETE /api/consignment", s.deleteConsignment)
	s.mux.HandleFunc("POST /api/result", s.addResult)
	s.mux.HandleFunc("POST /api/certificate", s.addCertificate)
	s.mux.HandleFunc("PUT /api/settings", s.putSettings)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// A write from another origin (a page in another tab) is refused: the
	// interface is same-origin and always sends JSON.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			writeError(w, http.StatusForbidden, errors.New("requests from another origin are refused"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) today() hc.Date { return hc.DateOf(s.now()) }
func (s *Server) stamp() string  { return s.now().Format(time.RFC3339) }

// ---------- reads ----------

type certView struct {
	hc.Certificate
	Current  bool     `json:"current"`
	Problems []string `json:"problems"`
}

type consignmentView struct {
	hc.Consignment
	Ready   bool   `json:"ready"`
	Draft   bool   `json:"draft"`
	Blocks  int    `json:"blocks"`
	Country string `json:"country"`
}

type stateResponse struct {
	Today          hc.Date            `json:"today"`
	DataFile       string             `json:"dataFile"`
	Settings       hc.Settings        `json:"settings"`
	Establishments []hc.Establishment `json:"establishments"`
	Approvals      []hc.ApprovalRow   `json:"approvals"`
	Requirements   []hc.Requirement   `json:"requirements"`
	Consignments   []consignmentView  `json:"consignments"`
	Certificates   []certView         `json:"certificates"`
	Unshipped      []hc.Unshipped     `json:"unshipped"`
	Authorities    any                `json:"authorities"`
	Presets        []hc.Preset        `json:"presets"`
	Rules          map[string]hc.Rule `json:"rules"`
	Defaults       map[string]int     `json:"defaults"`
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	out := stateResponse{Today: today, DataFile: s.store.Path(), Authorities: hc.Authorities, Presets: hc.Presets, Rules: hc.Rules,
		Defaults: map[string]int{"renewalLeadDays": hc.DefaultRenewalLeadDays, "applicationLeadDays": hc.DefaultApplicationLeadDays}}
	s.store.Read(func(b *hc.Book) {
		out.Settings = b.Settings
		out.Establishments = append([]hc.Establishment{}, b.Establishments...)
		out.Approvals = b.Approvals(today)
		out.Requirements = append([]hc.Requirement{}, b.Requirements...)
		out.Unshipped = b.WithoutCertificate(today)
		out.Consignments = []consignmentView{}
		for _, c := range b.Consignments {
			v, _ := b.Evaluate(c.ID)
			view := consignmentView{Consignment: c, Ready: v.Ready, Draft: v.Draft}
			for _, f := range v.Findings {
				if f.Level == "block" {
					view.Blocks++
				}
			}
			if e, ok := b.Establishment(c.EstablishmentID); ok {
				view.Country = e.Country
			}
			out.Consignments = append(out.Consignments, view)
		}
		current := b.CurrentCertificates()
		isCurrent := map[string]bool{}
		for _, c := range current {
			isCurrent[c.ID] = true
		}
		out.Certificates = []certView{}
		for _, c := range b.Certificates {
			view := certView{Certificate: c, Current: isCurrent[c.ID], Problems: []string{}}
			if view.Current {
				var ship hc.Date
				if con, ok := b.Consignment(c.ConsignmentID); ok {
					ship = con.ShipmentDate
				}
				view.Problems = append(view.Problems, hc.CertificateProblems(c, current, ship)...)
			}
			out.Certificates = append(out.Certificates, view)
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) verdict(w http.ResponseWriter, r *http.Request) {
	var v hc.Verdict
	var err error
	s.store.Read(func(b *hc.Book) { v, err = b.Evaluate(r.URL.Query().Get("id")) })
	if err != nil {
		writeError(w, statusOf(err), err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) application(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var text string
	var err error
	s.store.Read(func(b *hc.Book) { text, err = b.Application(id, string(s.today())) })
	if err != nil {
		writeError(w, statusOf(err), err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		// The filename carries only the tool's internal id, never a business's numbers.
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="hc-application-%s.txt"`, safeID(id)))
	}
	_, _ = io.WriteString(w, text)
}

func safeID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Server) lookup(w http.ResponseWriter, r *http.Request) {
	var out hc.Lookup
	s.store.Read(func(b *hc.Book) { out = b.FindByDocument(r.URL.Query().Get("doc")) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) putEstablishment(w http.ResponseWriter, r *http.Request) {
	var in hc.Establishment
	if !decodeBody(w, r, &in) {
		return
	}
	var out hc.Establishment
	err := s.store.Write(func(b *hc.Book) (err error) { out, err = b.PutEstablishment(in); return })
	respond(w, out, err)
}

func (s *Server) deleteEstablishment(w http.ResponseWriter, r *http.Request) {
	err := s.store.Write(func(b *hc.Book) error { return b.DeleteEstablishment(r.URL.Query().Get("id")) })
	respond(w, map[string]bool{"ok": true}, err)
}

func (s *Server) putRequirement(w http.ResponseWriter, r *http.Request) {
	var in hc.Requirement
	if !decodeBody(w, r, &in) {
		return
	}
	var out hc.Requirement
	err := s.store.Write(func(b *hc.Book) (err error) { out, err = b.PutRequirement(in); return })
	respond(w, out, err)
}

func (s *Server) deleteRequirement(w http.ResponseWriter, r *http.Request) {
	err := s.store.Write(func(b *hc.Book) error { return b.DeleteRequirement(r.URL.Query().Get("id")) })
	respond(w, map[string]bool{"ok": true}, err)
}

func (s *Server) addPreset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	var out hc.Requirement
	err := s.store.Write(func(b *hc.Book) (err error) { out, err = b.AddPreset(in.Key); return })
	respond(w, out, err)
}

// consignmentIn carries the weight and count as typed, so the strict number
// rules are applied here and nowhere in the browser.
type consignmentIn struct {
	hc.Consignment
	NetKg        string `json:"netKg"`
	PackagesText string `json:"packagesText"`
}

func (s *Server) putConsignment(w http.ResponseWriter, r *http.Request) {
	var in consignmentIn
	if !decodeBody(w, r, &in) {
		return
	}
	c := in.Consignment
	var err error
	if c.NetGrams, err = hc.ParseKg(in.NetKg); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("net weight: %w", err))
		return
	}
	if c.Packages, err = hc.ParseCount(in.PackagesText); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("packages: %w", err))
		return
	}
	var out hc.Consignment
	var warnings []string
	err = s.store.Write(func(b *hc.Book) (err error) { out, warnings, err = b.PutConsignment(c); return })
	if warnings == nil {
		warnings = []string{}
	}
	respond(w, map[string]any{"consignment": out, "warnings": warnings}, err)
}

func (s *Server) deleteConsignment(w http.ResponseWriter, r *http.Request) {
	err := s.store.Write(func(b *hc.Book) error { return b.DeleteConsignment(r.URL.Query().Get("id")) })
	respond(w, map[string]bool{"ok": true}, err)
}

func (s *Server) addResult(w http.ResponseWriter, r *http.Request) {
	var in struct {
		hc.TestResult
		ConsignmentID string `json:"consignmentId"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	var out hc.TestResult
	err := s.store.Write(func(b *hc.Book) (err error) {
		out, err = b.AddResult(in.ConsignmentID, in.TestResult, s.stamp())
		return
	})
	respond(w, out, err)
}

func (s *Server) addCertificate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		hc.Certificate
		NetKg        string `json:"netKg"`
		PackagesText string `json:"packagesText"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	c := in.Certificate
	var err error
	if c.NetGrams, err = hc.ParseKg(in.NetKg); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("net weight: %w", err))
		return
	}
	if c.Packages, err = hc.ParseCount(in.PackagesText); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("packages: %w", err))
		return
	}
	var out hc.Certificate
	var problems []string
	err = s.store.Write(func(b *hc.Book) (err error) { out, problems, err = b.RecordCertificate(c, s.stamp()); return })
	if problems == nil {
		problems = []string{}
	}
	respond(w, map[string]any{"certificate": out, "problems": problems}, err)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in hc.Settings
	if !decodeBody(w, r, &in) {
		return
	}
	if in.RenewalLeadDays < 0 || in.RenewalLeadDays > 730 || in.ApplicationLeadDays < 0 || in.ApplicationLeadDays > 90 {
		writeError(w, http.StatusBadRequest, errors.New("renewal warning 0-730 days, application lead 0-90 days"))
		return
	}
	err := s.store.Write(func(b *hc.Book) error { b.Settings = in; return nil })
	respond(w, in, err)
}

// ---------- plumbing ----------

func statusOf(err error) int {
	if errors.Is(err, hc.ErrNotFound) {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

func respond(w http.ResponseWriter, out any, err error) {
	if err != nil {
		writeError(w, statusOf(err), err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON"))
		return false
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the request: %w", err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
