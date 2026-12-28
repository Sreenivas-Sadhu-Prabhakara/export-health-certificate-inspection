package hc

import (
	"fmt"
	"strings"
)

// This file is the ONLY place the application layout is defined.
//
// It is this tool's own working layout. It is NOT the EIC's prescribed
// application (Annexure 57 / 57-A of the 2012 executive instructions), not a
// BFAR or FDA form, and not a health certificate. It gathers what those
// applications ask for so that the official form can be filled from it; check
// it against the current prescribed form before filing anything.

// LayoutNotice heads every application this tool prints.
const LayoutNotice = "THIS TOOL'S OWN WORKING LAYOUT - not the prescribed application form of the EIC/EIA, BFAR or FDA, and not a health certificate. Copy it onto the current official form, checked against that form, before filing."

// Application renders the per-consignment application summary as plain text.
// When the verdict is not ready every page is stamped DRAFT and the blocking
// findings are printed first.
func (b *Book) Application(consignmentID string, generated string) (string, error) {
	v, err := b.Evaluate(consignmentID)
	if err != nil {
		return "", err
	}
	c, _ := b.Consignment(consignmentID)
	e, _ := b.Establishment(c.EstablishmentID)
	if e == nil {
		e = &Establishment{}
	}
	var w strings.Builder
	line := func(label, value string) {
		if strings.TrimSpace(value) == "" {
			value = "(not recorded)"
		}
		fmt.Fprintf(&w, "  %-34s %s\n", label+":", value)
	}
	stamp := "READY TO APPLY - from what was recorded in this tool only"
	if !v.Ready {
		stamp = "DRAFT - NOT READY TO FILE"
	}
	fmt.Fprintf(&w, "%s\n", stamp)
	fmt.Fprintf(&w, "Application for an export health certificate - working summary\n")
	fmt.Fprintf(&w, "%s\n", LayoutNotice)
	fmt.Fprintf(&w, "Prepared %s by the Open MSME export health certificate organiser.\n\n", generated)

	if !v.Ready {
		fmt.Fprintf(&w, "WHAT STOPS THIS APPLICATION\n")
		for _, f := range v.Findings {
			if f.Level == "block" {
				fmt.Fprintf(&w, "  - %s\n", f.Text)
			}
		}
		w.WriteString("\n")
	}

	w.WriteString("1. ESTABLISHMENT\n")
	line("Name", e.Name)
	line("Certifying authority", authorityLabel(e.Authority))
	line("Approval number", e.ApprovalNo)
	line("Approval valid", rangeText(e.ValidFrom, e.ValidTo))
	line("Markets on the approval", listOr(e.Markets))

	w.WriteString("\n2. CONSIGNMENT\n")
	line("Your reference", c.Ref)
	line("Product", c.Product)
	line("Product category", c.Category)
	line("Species (scientific name)", c.Species)
	line("Lot / production codes", c.Lots)
	line("Net weight", gramsText(c.NetGrams))
	line("Packages", countText(c.Packages))
	line("Invoice number", c.InvoiceNo)

	w.WriteString("\n3. SHIPMENT\n")
	line("Destination market", c.Destination)
	line("Destination country", c.DestCountry)
	line("Consignee", c.Consignee)
	line("Port of loading", c.PortOfLoading)
	line("Vessel / flight", c.Transport)
	line("Planned shipment date", string(c.ShipmentDate))
	docLabel := "Shipping bill"
	if e.Country == Philippines {
		docLabel = "Export declaration"
	}
	line(docLabel, c.ShippingBill)

	w.WriteString("\n4. LABORATORY RESULTS\n")
	if v.Requirement == nil {
		w.WriteString("  No requirement recorded for this destination and category - the tests needed are not known to this tool.\n")
	} else {
		src := v.Requirement.Source
		if !v.Requirement.Confirmed {
			src += " [NOT CONFIRMED]"
		}
		line("Requirement source", src)
		for _, p := range v.Tests {
			if p.Result != nil {
				r := p.Result
				fmt.Fprintf(&w, "  - %s\n      lab %s, report %s, sampled %s, reported %s, result %s, report quotes %q\n      %s\n",
					p.Test, orNot(r.Lab), orNot(r.ReportNo), r.SampledOn, orNot(string(r.ReportOn)), strings.ToUpper(r.Outcome), r.ReportRef, p.Text)
			} else {
				fmt.Fprintf(&w, "  - %s\n      %s\n", p.Test, p.Text)
			}
		}
	}

	if v.Screen != nil {
		w.WriteString("\n5. PHILIPPINE SPECIES SCREEN\n")
		fmt.Fprintf(&w, "  %s\n", v.Screen.Message)
		line("BFAR export commodity clearance", c.Screen.ClearanceRef)
	}

	w.WriteString("\nDOCUMENTS TO ATTACH (as listed in the source named; check the current list)\n")
	docs, src := DocumentsIN, SrcEIC
	if e.Country == Philippines {
		docs, src = DocumentsPH, SrcBFAR
	}
	for _, d := range docs {
		fmt.Fprintf(&w, "  [ ] %s\n", d)
	}
	fmt.Fprintf(&w, "  Source: %s\n", src.Title)

	warned := false
	for _, f := range v.Findings {
		if f.Level == "warn" {
			if !warned {
				w.WriteString("\nTO NOTE\n")
				warned = true
			}
			fmt.Fprintf(&w, "  - %s\n", f.Text)
		}
	}
	fmt.Fprintf(&w, "\n%s\n", stamp)
	return w.String(), nil
}

func authorityLabel(code string) string {
	for _, a := range Authorities {
		if a.Code == code {
			return a.Label
		}
	}
	return code
}

func rangeText(from, to Date) string {
	if !to.Known() {
		return "expiry not recorded"
	}
	if !from.Known() {
		return "to " + string(to)
	}
	return string(from) + " to " + string(to)
}

func gramsText(g int64) string {
	if g <= 0 {
		return ""
	}
	return FormatKg(g)
}

func countText(n int64) string {
	if n <= 0 {
		return ""
	}
	return group(n)
}

func orNot(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(not recorded)"
	}
	return s
}
