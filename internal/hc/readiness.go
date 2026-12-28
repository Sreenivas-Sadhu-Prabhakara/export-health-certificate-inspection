package hc

import (
	"fmt"
)

// Finding is one reason a consignment is or is not ready, with the rule it
// came from. Level "block" stops the application; "warn" does not.
type Finding struct {
	Level string `json:"level"` // block, warn, ok
	Text  string `json:"text"`
	Rule  string `json:"rule"` // key into Rules, may be empty
}

// TestPlan is one required test, judged against the shipment date.
type TestPlan struct {
	Test          string      `json:"test"`
	EarliestDraw  Date        `json:"earliestDraw"` // from the sample age limit; empty = no limit recorded
	LatestDraw    Date        `json:"latestDraw"`   // from turnaround and lead; empty = turnaround not recorded
	State         string      `json:"state"`        // missing, pending, fail, stale, ok
	Result        *TestResult `json:"result"`
	Text          string      `json:"text"`
	TurnaroundSet bool        `json:"turnaroundSet"`
}

// Verdict is the readiness of one consignment for its health-certificate
// application. Ready is true only with no blocking finding; it means "nothing
// recorded here stops the application", never "the consignment complies".
type Verdict struct {
	ConsignmentID string        `json:"consignmentId"`
	Ready         bool          `json:"ready"`
	Draft         bool          `json:"draft"`
	Findings      []Finding     `json:"findings"`
	Tests         []TestPlan    `json:"tests"`
	Requirement   *Requirement  `json:"requirement"`
	Screen        *ScreenResult `json:"screen"`
	Certificates  []Certificate `json:"certificates"`
}

func (v *Verdict) add(level, rule, format string, args ...any) {
	v.Findings = append(v.Findings, Finding{level, fmt.Sprintf(format, args...), rule})
}

// ApprovalOn judges an approval on a given day. It returns "" when valid.
func ApprovalOn(e Establishment, day Date) string {
	switch {
	case !e.ValidTo.Known():
		return fmt.Sprintf("approval %s has no expiry date recorded, so the tool cannot say it is valid on %s", e.ApprovalNo, day)
	case e.ValidTo.Before(day):
		return fmt.Sprintf("approval %s expired on %s, before %s", e.ApprovalNo, e.ValidTo, day)
	case e.ValidFrom.Known() && e.ValidFrom.After(day):
		return fmt.Sprintf("approval %s starts on %s, after %s", e.ApprovalNo, e.ValidFrom, day)
	}
	return ""
}

// Evaluate judges a consignment against the book. Every check is made against
// the consignment's planned shipment date, not today, because that is the day
// the approval and the samples have to be good for.
func (b *Book) Evaluate(consignmentID string) (Verdict, error) {
	c, ok := b.Consignment(consignmentID)
	if !ok {
		return Verdict{}, fmt.Errorf("consignment %s: %w", consignmentID, ErrNotFound)
	}
	v := Verdict{ConsignmentID: c.ID, Findings: []Finding{}, Tests: []TestPlan{}, Certificates: []Certificate{}}
	for _, cert := range b.CurrentCertificates() {
		if cert.ConsignmentID == c.ID {
			v.Certificates = append(v.Certificates, cert)
		}
	}
	ship := c.ShipmentDate
	if !ship.Known() {
		v.add("block", "", "No shipment date is recorded. The approval and every sample are judged against it, so nothing can be checked yet.")
	}
	if c.NetGrams <= 0 || c.Packages <= 0 {
		v.add("block", "", "Net weight and number of packages are not both recorded; the certificate states them.")
	}

	e, _ := b.Establishment(c.EstablishmentID)
	if e != nil {
		v.approval(*e, *c, b.Settings)
	} else {
		v.add("block", "approval-valid", "The establishment this consignment names is not on the register.")
	}

	req, found := b.FindRequirement(c.Destination, c.Category)
	if !found {
		v.add("block", "requirement", "No test requirement is recorded for %s / %s. This tool cannot say which tests this certificate needs - that is not the same as needing none. Record the requirement from the destination's or the authority's current text.", c.Destination, c.Category)
	} else {
		v.Requirement = &req
		if !req.Confirmed {
			v.Draft = true
			v.add("block", "requirement", "The requirement for %s / %s is not confirmed against a current source. Check it, record the source and date, and confirm it.", req.Destination, req.Category)
		}
		if len(req.Tests) == 0 {
			v.add("warn", "requirement", "The requirement for %s / %s lists no tests. If that is what the source says, it stands; if the list is just unfinished, finish it.", req.Destination, req.Category)
		}
		for _, t := range req.Tests {
			v.Tests = append(v.Tests, planTest(t, *c, b.Settings))
		}
		for _, p := range v.Tests {
			if p.State != "ok" {
				v.add("block", testRule(e), "%s: %s", p.Test, p.Text)
			}
		}
	}

	if e != nil && e.Country == Philippines && e.Authority == "BFAR" {
		s := ScreenSpecies(c.Species, c.Screen)
		v.Screen = &s
		level := "warn"
		if s.Blocks {
			level = "block"
		}
		text := s.Message
		if !s.Blocks && c.Screen.ClearanceRef != "" {
			text += " BFAR clearance recorded: " + c.Screen.ClearanceRef + "."
		} else if s.Blocks && s.Outcome != ScreenBanned && s.Outcome != ScreenQuestion && c.Screen.ClearanceRef == "" {
			text += " Record the BFAR export commodity clearance reference once you have it."
		}
		v.add(level, "ph-species", "%s", text)
	}

	for _, cert := range v.Certificates {
		if ship.Known() && cert.IssuedOn.After(ship) {
			v.add("block", "hc-not-retro", "Certificate %s is dated %s, after the shipment date %s: an EU certificate cannot be issued retrospectively. Check the shipment date, or record a correction of the certificate.", cert.CertNo, cert.IssuedOn, ship)
			continue
		}
		v.add("warn", "", "Certificate %s is already recorded for this consignment (issued %s).", cert.CertNo, cert.IssuedOn)
	}

	v.Ready = true
	for _, f := range v.Findings {
		if f.Level == "block" {
			v.Ready = false
			v.Draft = true
		}
	}
	return v, nil
}

func testRule(e *Establishment) string {
	if e != nil && e.Country == Philippines {
		return "test-lab-ph"
	}
	return "test-per-lot"
}

func (v *Verdict) approval(e Establishment, c Consignment, s Settings) {
	rule := "approval-valid"
	if e.Country == Philippines {
		rule = "ph-approved"
	}
	if c.ShipmentDate.Known() {
		if why := ApprovalOn(e, c.ShipmentDate); why != "" {
			v.add("block", rule, "%s (%s): %s.", e.Name, e.Authority, why)
		} else if e.ValidTo.Known() && c.ShipmentDate.DaysUntil(e.ValidTo) < s.RenewalLeadDays {
			v.add("warn", "approval-renew", "Approval %s ends on %s, %d days after shipment. Renewal should already be applied for.", e.ApprovalNo, e.ValidTo, c.ShipmentDate.DaysUntil(e.ValidTo))
		}
	}
	if !hasKey(e.Markets, c.Destination) {
		v.add("block", rule, "Approval %s of %s does not list %s among its markets (it lists: %s). An establishment must be approved for the market it ships to.", e.ApprovalNo, e.Name, c.Destination, listOr(e.Markets))
	}
	if len(e.Categories) == 0 {
		v.add("warn", rule, "The product categories approval %s covers are not recorded, so the tool cannot check %s against it.", e.ApprovalNo, c.Category)
	} else if !hasKey(e.Categories, c.Category) {
		v.add("block", rule, "Approval %s does not list %s among its product categories (it lists: %s).", e.ApprovalNo, c.Category, listOr(e.Categories))
	}
}

func listOr(list []string) string {
	if len(list) == 0 {
		return "nothing recorded"
	}
	out := ""
	for i, s := range list {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// planTest works out the sampling window and judges the current results.
// A fail that no correction has replaced stands, whatever else was recorded:
// a retest does not undo a failed consignment.
func planTest(t TestReq, c Consignment, s Settings) TestPlan {
	p := TestPlan{Test: t.Name, TurnaroundSet: t.TurnaroundDays != nil}
	ship := c.ShipmentDate
	if ship.Known() {
		if t.MaxAgeDays != nil {
			p.EarliestDraw = ship.AddDays(-*t.MaxAgeDays)
		}
		if t.TurnaroundDays != nil {
			p.LatestDraw = ship.AddDays(-*t.TurnaroundDays - s.ApplicationLeadDays)
		}
	}
	var mine []TestResult
	for _, r := range CurrentResults(c.Results) {
		if Key(r.Test) == Key(t.Name) {
			mine = append(mine, r)
		}
	}
	window := func() string {
		switch {
		case p.EarliestDraw.Known() && p.LatestDraw.Known():
			return fmt.Sprintf("draw the sample between %s and %s", p.EarliestDraw, p.LatestDraw)
		case p.LatestDraw.Known():
			return fmt.Sprintf("draw the sample by %s", p.LatestDraw)
		case p.EarliestDraw.Known():
			return fmt.Sprintf("draw the sample on or after %s (record the lab's turnaround for a latest date)", p.EarliestDraw)
		case !ship.Known():
			return "record the shipment date to get a sampling window"
		}
		return "record the lab's turnaround to get a latest sampling date"
	}
	for i := range mine {
		if mine[i].Outcome == Fail {
			p.State, p.Result = "fail", &mine[i]
			p.Text = fmt.Sprintf("FAILED on report %s (sampled %s). This consignment cannot be certified on this result.", mine[i].ReportNo, mine[i].SampledOn)
			return p
		}
	}
	if len(mine) == 0 {
		p.State, p.Text = "missing", "no result recorded - "+window()+"."
		return p
	}
	// judge the latest-sampled current result
	r := mine[len(mine)-1]
	p.Result = &r
	switch {
	case r.Outcome == Pending:
		p.State, p.Text = "pending", fmt.Sprintf("sampled %s, result not yet in.", r.SampledOn)
		if p.LatestDraw.Known() && r.SampledOn.After(p.LatestDraw) {
			p.Text += fmt.Sprintf(" It was drawn after the latest date (%s), so it may not be back in time.", p.LatestDraw)
		}
	case !ship.Known():
		p.State, p.Text = "stale", "passed, but with no shipment date it cannot be judged in time."
	case r.SampledOn.After(ship):
		p.State, p.Text = "stale", fmt.Sprintf("sampled %s, after the shipment date %s.", r.SampledOn, ship)
	case p.EarliestDraw.Known() && r.SampledOn.Before(p.EarliestDraw):
		p.State, p.Text = "stale", fmt.Sprintf("sampled %s, more than %d days before shipment on %s. Sample again.", r.SampledOn, *t.MaxAgeDays, ship)
	case r.ReportOn.After(ship):
		p.State, p.Text = "stale", fmt.Sprintf("the report is dated %s, after the shipment date %s.", r.ReportOn, ship)
	case !r.LabOK:
		p.State, p.Text = "lab", fmt.Sprintf("the lab %q is not marked as one the certifying authority accepts.", r.Lab)
	case Key(c.InvoiceNo) == "":
		p.State, p.Text = "ref", "the consignment has no invoice number, so the report cannot be matched to it."
	case Key(r.ReportRef) != Key(c.InvoiceNo):
		p.State, p.Text = "ref", fmt.Sprintf("the report quotes %q but the consignment's invoice is %q: is this report for another consignment?", r.ReportRef, c.InvoiceNo)
	default:
		p.State, p.Text = "ok", fmt.Sprintf("passed, report %s, sampled %s.", r.ReportNo, r.SampledOn)
	}
	return p
}
