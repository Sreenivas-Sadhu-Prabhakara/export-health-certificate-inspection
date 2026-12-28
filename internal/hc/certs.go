package hc

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Document kinds a certificate is stored against.
const (
	ShippingBill      = "shipping-bill"      // India
	ExportDeclaration = "export-declaration" // Philippines
)

// RecordCertificate appends an issued certificate. A correction names the
// entry it replaces in Supersedes and gives a reason; the original stays on
// the register, marked as replaced. now is the moment of entry.
func (b *Book) RecordCertificate(in Certificate, now string) (Certificate, []string, error) {
	c, ok := b.Consignment(in.ConsignmentID)
	if !ok {
		return in, nil, errors.New("choose the consignment this certificate was issued for")
	}
	in.CertNo, in.DocNo = strings.TrimSpace(in.CertNo), strings.TrimSpace(in.DocNo)
	if in.CertNo == "" {
		return in, nil, errors.New("give the certificate number printed on it")
	}
	if in.Authority == "" {
		return in, nil, errors.New("choose the authority that issued the certificate")
	}
	if !AuthorityKnown(in.Authority) {
		return in, nil, fmt.Errorf("unknown authority %q", in.Authority)
	}
	if in.DocKind != ShippingBill && in.DocKind != ExportDeclaration {
		return in, nil, errors.New("say whether the number is a shipping bill or an export declaration")
	}
	var err error
	if in.IssuedOn, err = ParseDate(string(in.IssuedOn)); err != nil {
		return in, nil, err
	}
	if !in.IssuedOn.Known() {
		return in, nil, errors.New("give the date printed on the certificate")
	}
	if err := notAfterToday("the issue date", in.IssuedOn, now); err != nil {
		return in, nil, err
	}
	if in.NetGrams <= 0 || in.Packages <= 0 {
		return in, nil, errors.New("give the net weight and packages the certificate states")
	}
	current := b.CurrentCertificates()
	if in.Supersedes != "" {
		found := false
		for _, o := range b.Certificates {
			if o.ID == in.Supersedes {
				found = true
			}
			if o.Supersedes == in.Supersedes {
				return in, nil, fmt.Errorf("entry %s has already been corrected by %s", in.Supersedes, o.ID)
			}
		}
		if !found {
			return in, nil, fmt.Errorf("entry %s is not on the register", in.Supersedes)
		}
		if strings.TrimSpace(in.Reason) == "" {
			return in, nil, errors.New("say why the earlier entry is being corrected")
		}
	}
	for _, o := range current {
		if o.ID != in.Supersedes && Key(o.CertNo) == Key(in.CertNo) && o.Authority == in.Authority {
			return in, nil, fmt.Errorf("certificate %s is already recorded (as %s, entry %s): record a correction of that entry instead", in.CertNo, o.CertNo, o.ID)
		}
	}
	snap := Snapshot{ConsignmentRef: c.Ref, Destination: c.Destination, ShipmentDate: c.ShipmentDate,
		NetGrams: c.NetGrams, Packages: c.Packages, InvoiceNo: c.InvoiceNo}
	if e, ok := b.Establishment(c.EstablishmentID); ok {
		snap.Establishment, snap.ApprovalNo, snap.ApprovalTo = e.Name, e.ApprovalNo, e.ValidTo
	}
	in.Snapshot = snap
	in.ID, in.RecordedAt = b.newID("H"), now
	in.Seq = len(b.Certificates) + 1
	b.Certificates = append(b.Certificates, in)
	return in, CertificateProblems(in, b.CurrentCertificates(), c.ShipmentDate), nil
}

// CurrentCertificates are the entries no correction has replaced, by entry number.
func (b *Book) CurrentCertificates() []Certificate {
	replaced := map[string]bool{}
	for _, c := range b.Certificates {
		if c.Supersedes != "" {
			replaced[c.Supersedes] = true
		}
	}
	out := []Certificate{}
	for _, c := range b.Certificates {
		if !replaced[c.ID] {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// CertificateProblems are the checks of one current certificate against what
// was recorded about its consignment when it was entered, plus the
// consignment's shipment date now (ship), which a later edit may have moved.
func CertificateProblems(c Certificate, current []Certificate, ship Date) []string {
	var out []string
	s := c.Snapshot
	if s.ShipmentDate.Known() && c.IssuedOn.After(s.ShipmentDate) {
		out = append(out, fmt.Sprintf("issued %s, after the shipment date %s: an EU certificate cannot be issued retrospectively (%s, %s).", c.IssuedOn, s.ShipmentDate, Rules["hc-not-retro"].Where, "EIC 2012"))
	} else if ship.Known() && c.IssuedOn.After(ship) {
		out = append(out, fmt.Sprintf("issued %s, after the shipment date %s now on the consignment (it was %s when this was entered): an EU certificate cannot be issued retrospectively (%s, %s).", c.IssuedOn, ship, s.ShipmentDate, Rules["hc-not-retro"].Where, "EIC 2012"))
	}
	if c.NetGrams != s.NetGrams || c.Packages != s.Packages {
		out = append(out, fmt.Sprintf("states %s in %d packages; the consignment said %s in %d.", FormatKg(c.NetGrams), c.Packages, FormatKg(s.NetGrams), s.Packages))
	}
	if !s.ApprovalTo.Known() {
		out = append(out, fmt.Sprintf("approval %s had no expiry recorded when this was entered.", s.ApprovalNo))
	} else if s.ApprovalTo.Before(c.IssuedOn) {
		out = append(out, fmt.Sprintf("issued %s, after approval %s expired on %s.", c.IssuedOn, s.ApprovalNo, s.ApprovalTo))
	}
	if Key(c.DocNo) == "" {
		out = append(out, "no shipping bill or export declaration number is recorded yet.")
	}
	for _, o := range current {
		if o.ID != c.ID && Key(c.DocNo) != "" && Key(o.DocNo) == Key(c.DocNo) && o.ConsignmentID != c.ConsignmentID {
			out = append(out, fmt.Sprintf("document %s is also recorded on certificate %s for another consignment.", c.DocNo, o.CertNo))
		}
	}
	return out
}

// Lookup is the answer to "which certificate covers this shipping bill?".
type Lookup struct {
	Query      string        `json:"query"`
	Matches    []Certificate `json:"matches"`
	Replaced   []Certificate `json:"replaced"`   // matching entries a correction replaced
	LookAlikes []Certificate `json:"lookAlikes"` // same digits, different letters
	Message    string        `json:"message"`
}

// FindByDocument looks a shipping bill or export declaration up with case,
// spaces and punctuation folded away, and shows look-alikes beside a miss.
func (b *Book) FindByDocument(q string) Lookup {
	out := Lookup{Query: q, Matches: []Certificate{}, Replaced: []Certificate{}, LookAlikes: []Certificate{}}
	key := Key(q)
	if key == "" {
		out.Message = "Type a shipping bill or export declaration number."
		return out
	}
	current := map[string]bool{}
	for _, c := range b.CurrentCertificates() {
		current[c.ID] = true
	}
	for _, c := range b.Certificates {
		switch {
		case Key(c.DocNo) == key && current[c.ID]:
			out.Matches = append(out.Matches, c)
		case Key(c.DocNo) == key:
			out.Replaced = append(out.Replaced, c)
		case digits(key) != "" && digits(c.DocNo) == digits(key) && current[c.ID]:
			out.LookAlikes = append(out.LookAlikes, c)
		}
	}
	switch {
	case len(out.Matches) == 1:
		out.Message = fmt.Sprintf("One current certificate is recorded against %s.", q)
	case len(out.Matches) > 1:
		out.Message = fmt.Sprintf("%d current certificates are recorded against %s. Check that is right.", len(out.Matches), q)
	default:
		out.Message = fmt.Sprintf("NO certificate is recorded against %s in this register. That does not mean none was issued - only that none was entered here.", q)
	}
	return out
}

// Unshipped is a consignment whose shipment date has come with no current certificate.
type Unshipped struct {
	ConsignmentID string `json:"consignmentId"`
	Ref           string `json:"ref"`
	ShipmentDate  Date   `json:"shipmentDate"`
	Destination   string `json:"destination"`
	DaysPast      int    `json:"daysPast"`
}

// WithoutCertificate lists consignments whose shipment date is on or before
// today and which have no current certificate recorded.
func (b *Book) WithoutCertificate(today Date) []Unshipped {
	has := map[string]bool{}
	for _, c := range b.CurrentCertificates() {
		has[c.ConsignmentID] = true
	}
	out := []Unshipped{}
	for _, c := range b.Consignments {
		if c.ShipmentDate.Known() && !c.ShipmentDate.After(today) && !has[c.ID] {
			out = append(out, Unshipped{c.ID, c.Ref, c.ShipmentDate, c.Destination, c.ShipmentDate.DaysUntil(today)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ShipmentDate < out[j].ShipmentDate })
	return out
}

// ApprovalRow is one line of the approvals board.
type ApprovalRow struct {
	Establishment Establishment `json:"establishment"`
	Status        string        `json:"status"` // expired, renew, ok, unknown
	DaysLeft      *int          `json:"daysLeft"`
	Text          string        `json:"text"`
}

// Approvals judges every establishment's approval on a day, worst first.
func (b *Book) Approvals(today Date) []ApprovalRow {
	rank := map[string]int{"expired": 0, "unknown": 1, "renew": 2, "notyet": 3, "ok": 4}
	out := []ApprovalRow{}
	for _, e := range b.Establishments {
		row := ApprovalRow{Establishment: e}
		switch {
		case !e.ValidTo.Known():
			row.Status, row.Text = "unknown", "No expiry date recorded: treated as not valid until you record it."
		default:
			d := today.DaysUntil(e.ValidTo)
			row.DaysLeft = &d
			switch {
			case d < 0:
				row.Status, row.Text = "expired", fmt.Sprintf("Expired %d days ago, on %s.", -d, e.ValidTo)
			case e.ValidFrom.Known() && e.ValidFrom.After(today):
				row.Status, row.Text = "notyet", fmt.Sprintf("Starts on %s.", e.ValidFrom)
			case d < b.Settings.RenewalLeadDays:
				row.Status, row.Text = "renew", fmt.Sprintf("%d days left, inside your %d-day renewal window. The EIC 2012 instructions ask for the renewal application at least %d days before expiry.", d, b.Settings.RenewalLeadDays, DefaultRenewalLeadDays)
			default:
				row.Status, row.Text = "ok", fmt.Sprintf("%d days left, to %s.", d, e.ValidTo)
			}
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Status] < rank[out[j].Status] })
	return out
}
