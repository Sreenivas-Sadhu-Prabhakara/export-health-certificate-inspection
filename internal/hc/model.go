package hc

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Establishment is an approved plant, vessel or facility and its approval.
type Establishment struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Country    string   `json:"country"`   // IN or PH
	Authority  string   `json:"authority"` // one of Authorities
	ApprovalNo string   `json:"approvalNo"`
	Markets    []string `json:"markets"`    // destinations the approval covers, e.g. EU
	Categories []string `json:"categories"` // product categories the approval covers; empty = not recorded
	ValidFrom  Date     `json:"validFrom"`
	ValidTo    Date     `json:"validTo"` // valid through the whole of this day; empty = not recorded
	Note       string   `json:"note"`
}

// TestReq is one test a requirement asks for.
type TestReq struct {
	Name string `json:"name"`
	// MaxAgeDays: the sample may be drawn at most this many days before the
	// shipment date. Nil = no age limit recorded.
	MaxAgeDays *int `json:"maxAgeDays"`
	// TurnaroundDays: the lab's days from sample to report. Nil = not recorded,
	// so no latest sampling date can be worked out.
	TurnaroundDays *int `json:"turnaroundDays"`
}

// Requirement is what one destination asks of one product category, as the
// owner recorded it from a named document. Confirmed is the owner's statement
// that they checked it against the current text.
type Requirement struct {
	ID          string    `json:"id"`
	Destination string    `json:"destination"`
	Category    string    `json:"category"`
	Tests       []TestReq `json:"tests"`
	Source      string    `json:"source"`
	CheckedOn   Date      `json:"checkedOn"`
	Confirmed   bool      `json:"confirmed"`
}

// TestResult is one lab result as recorded. Results are never edited or
// removed: a mistake is fixed by a new result that names the one it replaces.
type TestResult struct {
	ID         string `json:"id"`
	RecordedAt string `json:"recordedAt"` // when it was typed in (set by the tool)
	Test       string `json:"test"`
	SampledOn  Date   `json:"sampledOn"`
	ReportOn   Date   `json:"reportOn"`
	Lab        string `json:"lab"`
	LabOK      bool   `json:"labOk"` // owner states the lab is one the authority accepts
	ReportNo   string `json:"reportNo"`
	ReportRef  string `json:"reportRef"` // the invoice / PO number printed on the report
	Outcome    string `json:"outcome"`   // pending, pass, fail
	Supersedes string `json:"supersedes"`
	Reason     string `json:"reason"`
}

// Outcomes a result can have.
const (
	Pending = "pending"
	Pass    = "pass"
	Fail    = "fail"
)

// Consignment is one shipment that needs a certificate.
type Consignment struct {
	ID              string       `json:"id"`
	Ref             string       `json:"ref"` // the owner's own reference
	EstablishmentID string       `json:"establishmentId"`
	Destination     string       `json:"destination"` // market, e.g. EU
	DestCountry     string       `json:"destCountry"`
	Category        string       `json:"category"`
	Product         string       `json:"product"`
	Species         string       `json:"species"` // scientific name
	Lots            string       `json:"lots"`    // production / lot codes
	NetGrams        int64        `json:"netGrams"`
	Packages        int64        `json:"packages"`
	InvoiceNo       string       `json:"invoiceNo"`
	Consignee       string       `json:"consignee"`
	PortOfLoading   string       `json:"portOfLoading"`
	Transport       string       `json:"transport"` // vessel / flight
	ShipmentDate    Date         `json:"shipmentDate"`
	ShippingBill    string       `json:"shippingBill"` // shipping bill (IN) or export declaration (PH), if known yet
	Screen          ScreenInput  `json:"screen"`
	Results         []TestResult `json:"results"`
}

// ScreenInput is what the Philippine species screen asks.
type ScreenInput struct {
	Coral        string `json:"coral"` // yes, no, or "" (not answered)
	CITESI       string `json:"citesI"`
	SizeMM       int    `json:"sizeMM"`       // smallest piece in the lot, mm; 0 = not given
	SizeInside   bool   `json:"sizeInside"`   // measured inside rather than outside
	ClearanceRef string `json:"clearanceRef"` // BFAR export commodity clearance reference
}

// Certificate is one issued certificate as recorded. Entries are never edited
// or removed; a correction is a new entry naming the one it replaces. The
// Snapshot holds what the certificate was read against when it was recorded,
// so a later edit of the consignment or the approval cannot rewrite it.
type Certificate struct {
	ID            string   `json:"id"`
	Seq           int      `json:"seq"`
	RecordedAt    string   `json:"recordedAt"`
	ConsignmentID string   `json:"consignmentId"`
	CertNo        string   `json:"certNo"`
	Authority     string   `json:"authority"`
	IssuedOn      Date     `json:"issuedOn"`
	DocKind       string   `json:"docKind"` // shipping-bill or export-declaration
	DocNo         string   `json:"docNo"`
	NetGrams      int64    `json:"netGrams"`
	Packages      int64    `json:"packages"`
	Supersedes    string   `json:"supersedes"`
	Reason        string   `json:"reason"`
	Snapshot      Snapshot `json:"snapshot"`
}

// Snapshot is the governing data at the moment a certificate was recorded.
type Snapshot struct {
	ConsignmentRef string `json:"consignmentRef"`
	Destination    string `json:"destination"`
	ShipmentDate   Date   `json:"shipmentDate"`
	NetGrams       int64  `json:"netGrams"`
	Packages       int64  `json:"packages"`
	InvoiceNo      string `json:"invoiceNo"`
	Establishment  string `json:"establishment"`
	ApprovalNo     string `json:"approvalNo"`
	ApprovalTo     Date   `json:"approvalTo"`
}

// Settings the owner can change.
type Settings struct {
	RenewalLeadDays     int `json:"renewalLeadDays"`
	ApplicationLeadDays int `json:"applicationLeadDays"`
}

// Book is everything the tool keeps.
type Book struct {
	Version        int             `json:"version"`
	NextID         int             `json:"nextId"`
	Settings       Settings        `json:"settings"`
	Establishments []Establishment `json:"establishments"`
	Requirements   []Requirement   `json:"requirements"`
	Consignments   []Consignment   `json:"consignments"`
	Certificates   []Certificate   `json:"certificates"`
}

// New is an empty book with default settings.
func New() *Book {
	b := &Book{Version: 1, Settings: Settings{DefaultRenewalLeadDays, DefaultApplicationLeadDays}}
	b.Normalise()
	return b
}

// Normalise fills nil slices so JSON shows [] and loops need no nil checks.
func (b *Book) Normalise() {
	if b.Establishments == nil {
		b.Establishments = []Establishment{}
	}
	if b.Requirements == nil {
		b.Requirements = []Requirement{}
	}
	if b.Consignments == nil {
		b.Consignments = []Consignment{}
	}
	if b.Certificates == nil {
		b.Certificates = []Certificate{}
	}
	for i := range b.Consignments {
		if b.Consignments[i].Results == nil {
			b.Consignments[i].Results = []TestResult{}
		}
	}
	for i := range b.Establishments {
		if b.Establishments[i].Markets == nil {
			b.Establishments[i].Markets = []string{}
		}
		if b.Establishments[i].Categories == nil {
			b.Establishments[i].Categories = []string{}
		}
	}
}

func (b *Book) newID(prefix string) string {
	b.NextID++
	return prefix + strconv.Itoa(b.NextID)
}

// ErrNotFound is wrapped when an id names nothing.
var ErrNotFound = errors.New("not found")

// Establishment finds one by id.
func (b *Book) Establishment(id string) (*Establishment, bool) {
	for i := range b.Establishments {
		if b.Establishments[i].ID == id {
			return &b.Establishments[i], true
		}
	}
	return nil, false
}

// Consignment finds one by id.
func (b *Book) Consignment(id string) (*Consignment, bool) {
	for i := range b.Consignments {
		if b.Consignments[i].ID == id {
			return &b.Consignments[i], true
		}
	}
	return nil, false
}

func cleanList(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[Key(s)] {
			continue
		}
		seen[Key(s)] = true
		out = append(out, s)
	}
	return out
}

func hasKey(list []string, s string) bool {
	for _, x := range list {
		if Key(x) == Key(s) {
			return true
		}
	}
	return false
}

// PutEstablishment adds (empty ID) or replaces one.
func (b *Book) PutEstablishment(e Establishment) (Establishment, error) {
	e.Name, e.ApprovalNo = strings.TrimSpace(e.Name), strings.TrimSpace(e.ApprovalNo)
	if e.Name == "" || e.ApprovalNo == "" {
		return e, errors.New("an establishment needs its name and its approval number")
	}
	if e.Country != India && e.Country != Philippines {
		return e, errors.New("choose India or the Philippines")
	}
	if e.Authority == "" {
		return e, errors.New("choose the approving / certifying authority")
	}
	if !AuthorityKnown(e.Authority) {
		return e, fmt.Errorf("unknown authority %q", e.Authority)
	}
	var err error
	if e.ValidFrom, err = ParseDate(string(e.ValidFrom)); err != nil {
		return e, err
	}
	if e.ValidTo, err = ParseDate(string(e.ValidTo)); err != nil {
		return e, err
	}
	if e.ValidFrom.Known() && e.ValidTo.Known() && e.ValidTo.Before(e.ValidFrom) {
		return e, errors.New("the approval cannot end before it starts")
	}
	e.Markets, e.Categories = cleanList(e.Markets), cleanList(e.Categories)
	for _, o := range b.Establishments {
		if o.ID != e.ID && Key(o.ApprovalNo) == Key(e.ApprovalNo) && o.Country == e.Country {
			return e, fmt.Errorf("approval number %q is already on the register as %q", e.ApprovalNo, o.Name)
		}
	}
	if e.ID == "" {
		e.ID = b.newID("E")
		b.Establishments = append(b.Establishments, e)
		return e, nil
	}
	old, ok := b.Establishment(e.ID)
	if !ok {
		return e, fmt.Errorf("establishment %s: %w", e.ID, ErrNotFound)
	}
	*old = e
	return e, nil
}

// DeleteEstablishment removes one no consignment points at.
func (b *Book) DeleteEstablishment(id string) error {
	for _, c := range b.Consignments {
		if c.EstablishmentID == id {
			return fmt.Errorf("consignment %s is from this establishment: it stays on the register", c.Ref)
		}
	}
	for i, e := range b.Establishments {
		if e.ID == id {
			b.Establishments = append(b.Establishments[:i], b.Establishments[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("establishment %s: %w", id, ErrNotFound)
}

func validTests(tests []TestReq) ([]TestReq, error) {
	out := []TestReq{}
	seen := map[string]bool{}
	for _, t := range tests {
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			continue
		}
		if seen[Key(t.Name)] {
			return nil, fmt.Errorf("the test %q is listed twice", t.Name)
		}
		seen[Key(t.Name)] = true
		for _, n := range []*int{t.MaxAgeDays, t.TurnaroundDays} {
			if n != nil && (*n < 0 || *n > 3650) {
				return nil, fmt.Errorf("days for %q must be between 0 and 3650", t.Name)
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// PutRequirement adds or replaces a requirement.
func (b *Book) PutRequirement(r Requirement) (Requirement, error) {
	r.Destination, r.Category, r.Source = strings.TrimSpace(r.Destination), strings.TrimSpace(r.Category), strings.TrimSpace(r.Source)
	if r.Destination == "" || r.Category == "" {
		return r, errors.New("a requirement needs a destination and a product category")
	}
	var err error
	if r.Tests, err = validTests(r.Tests); err != nil {
		return r, err
	}
	if r.CheckedOn, err = ParseDate(string(r.CheckedOn)); err != nil {
		return r, err
	}
	if r.Confirmed && (r.Source == "" || !r.CheckedOn.Known()) {
		return r, errors.New("to confirm a requirement, say where it comes from and when you checked it")
	}
	for _, o := range b.Requirements {
		if o.ID != r.ID && Key(o.Destination) == Key(r.Destination) && Key(o.Category) == Key(r.Category) {
			return r, fmt.Errorf("%s / %s is already recorded (as %s / %s): edit that one", r.Destination, r.Category, o.Destination, o.Category)
		}
	}
	if r.ID == "" {
		r.ID = b.newID("R")
		b.Requirements = append(b.Requirements, r)
		return r, nil
	}
	for i := range b.Requirements {
		if b.Requirements[i].ID == r.ID {
			b.Requirements[i] = r
			return r, nil
		}
	}
	return r, fmt.Errorf("requirement %s: %w", r.ID, ErrNotFound)
}

// AddPreset loads a starter requirement, unconfirmed.
func (b *Book) AddPreset(key string) (Requirement, error) {
	for _, p := range Presets {
		if p.Key == key {
			return b.PutRequirement(Requirement{Destination: p.Destination, Category: p.Category, Tests: p.Tests, Source: p.Source})
		}
	}
	return Requirement{}, fmt.Errorf("preset %q: %w", key, ErrNotFound)
}

// DeleteRequirement removes a requirement.
func (b *Book) DeleteRequirement(id string) error {
	for i, r := range b.Requirements {
		if r.ID == id {
			b.Requirements = append(b.Requirements[:i], b.Requirements[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("requirement %s: %w", id, ErrNotFound)
}

// FindRequirement matches destination and category with case, spaces and
// punctuation folded away.
func (b *Book) FindRequirement(destination, category string) (Requirement, bool) {
	for _, r := range b.Requirements {
		if Key(r.Destination) == Key(destination) && Key(r.Category) == Key(category) {
			return r, true
		}
	}
	return Requirement{}, false
}

// PutConsignment adds or replaces a consignment's details; its results are
// kept as they are. It returns warnings naming recorded certificates whose
// figures now differ from the consignment.
func (b *Book) PutConsignment(c Consignment) (Consignment, []string, error) {
	c.Ref = strings.TrimSpace(c.Ref)
	if c.Ref == "" {
		return c, nil, errors.New("give the consignment a reference of your own")
	}
	if _, ok := b.Establishment(c.EstablishmentID); !ok {
		return c, nil, errors.New("choose the establishment the consignment is processed in")
	}
	if strings.TrimSpace(c.Destination) == "" || strings.TrimSpace(c.Category) == "" {
		return c, nil, errors.New("a consignment needs its destination market and product category")
	}
	if c.NetGrams < 0 || c.Packages < 0 {
		return c, nil, errors.New("quantities cannot be negative")
	}
	var err error
	if c.ShipmentDate, err = ParseDate(string(c.ShipmentDate)); err != nil {
		return c, nil, err
	}
	for _, v := range []string{c.Screen.Coral, c.Screen.CITESI} {
		if v != "" && v != "yes" && v != "no" {
			return c, nil, fmt.Errorf("unknown answer %q", v)
		}
	}
	if c.Screen.SizeMM < 0 || c.Screen.SizeMM > 10000 {
		return c, nil, errors.New("the shell size must be between 0 and 10000 mm")
	}
	for _, o := range b.Consignments {
		if o.ID != c.ID && Key(o.Ref) == Key(c.Ref) {
			return c, nil, fmt.Errorf("reference %q is already used by consignment %q", c.Ref, o.Ref)
		}
	}
	if c.ID == "" {
		c.ID = b.newID("C")
		c.Results = []TestResult{}
		b.Consignments = append(b.Consignments, c)
		return c, nil, nil
	}
	old, ok := b.Consignment(c.ID)
	if !ok {
		return c, nil, fmt.Errorf("consignment %s: %w", c.ID, ErrNotFound)
	}
	c.Results = old.Results
	*old = c
	var warn []string
	for _, cert := range b.CurrentCertificates() {
		if cert.ConsignmentID != c.ID {
			continue
		}
		if c.ShipmentDate.Known() && cert.IssuedOn.After(c.ShipmentDate) {
			warn = append(warn, fmt.Sprintf("certificate %s is dated %s, after the new shipment date %s: an EU certificate cannot be issued retrospectively.", cert.CertNo, cert.IssuedOn, c.ShipmentDate))
		}
		if cert.NetGrams != c.NetGrams || cert.Packages != c.Packages {
			warn = append(warn, fmt.Sprintf("certificate %s still records %s in %d packages; the consignment now says %s in %d. Record a correction of the certificate if it was reissued.",
				cert.CertNo, FormatKg(cert.NetGrams), cert.Packages, FormatKg(c.NetGrams), c.Packages))
		}
	}
	return c, warn, nil
}

// DeleteConsignment removes one that has no certificate recorded.
func (b *Book) DeleteConsignment(id string) error {
	for _, cert := range b.Certificates {
		if cert.ConsignmentID == id {
			return errors.New("a certificate is recorded against this consignment: it stays on the register")
		}
	}
	for i, c := range b.Consignments {
		if c.ID == id {
			if len(c.Results) > 0 {
				return errors.New("lab results are recorded against this consignment: it stays on the register")
			}
			b.Consignments = append(b.Consignments[:i], b.Consignments[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("consignment %s: %w", id, ErrNotFound)
}

// AddResult appends a lab result. now is the moment of entry.
func (b *Book) AddResult(consignmentID string, r TestResult, now string) (TestResult, error) {
	c, ok := b.Consignment(consignmentID)
	if !ok {
		return r, fmt.Errorf("consignment %s: %w", consignmentID, ErrNotFound)
	}
	r.Test = strings.TrimSpace(r.Test)
	if r.Test == "" {
		return r, errors.New("name the test this result is for")
	}
	if r.Outcome != Pending && r.Outcome != Pass && r.Outcome != Fail {
		return r, errors.New("the result must be pending, pass or fail")
	}
	var err error
	if r.SampledOn, err = ParseDate(string(r.SampledOn)); err != nil {
		return r, err
	}
	if !r.SampledOn.Known() {
		return r, errors.New("give the date the sample was drawn")
	}
	if r.ReportOn, err = ParseDate(string(r.ReportOn)); err != nil {
		return r, err
	}
	if r.Outcome != Pending && !r.ReportOn.Known() {
		return r, errors.New("a pass or fail needs the date of the lab report")
	}
	if r.ReportOn.Known() && r.ReportOn.Before(r.SampledOn) {
		return r, errors.New("the report cannot be dated before the sample was drawn")
	}
	if err := notAfterToday("the sample date", r.SampledOn, now); err != nil {
		return r, err
	}
	if err := notAfterToday("the report date", r.ReportOn, now); err != nil {
		return r, err
	}
	if r.Supersedes != "" {
		found := false
		for _, o := range c.Results {
			if o.ID == r.Supersedes {
				found = true
			}
			if o.Supersedes == r.Supersedes {
				return r, fmt.Errorf("result %s has already been corrected by %s", r.Supersedes, o.ID)
			}
		}
		if !found {
			return r, fmt.Errorf("result %s is not on this consignment", r.Supersedes)
		}
		if strings.TrimSpace(r.Reason) == "" {
			return r, errors.New("say why the earlier result is being corrected")
		}
	}
	r.ID, r.RecordedAt = b.newID("T"), now
	c.Results = append(c.Results, r)
	return r, nil
}

// CurrentResults are the results no later entry has replaced, in any order
// of recording.
func CurrentResults(results []TestResult) []TestResult {
	replaced := map[string]bool{}
	for _, r := range results {
		if r.Supersedes != "" {
			replaced[r.Supersedes] = true
		}
	}
	out := []TestResult{}
	for _, r := range results {
		if !replaced[r.ID] {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SampledOn < out[j].SampledOn })
	return out
}
