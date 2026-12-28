package hc

import (
	"errors"
	"strings"
	"testing"
)

const now = "2027-03-25T10:00:00+05:30" // after every date the fixtures record

func ip(n int) *int { return &n }

// fixture: one EIC establishment approved for the EU, a confirmed shrimp
// requirement, and a consignment shipping 2027-03-20.
func fixture(t *testing.T) (*Book, Consignment) {
	t.Helper()
	b := New()
	e, err := b.PutEstablishment(Establishment{Name: "Coast Foods Unit 2", Country: India, Authority: "EIC", ApprovalNo: "1234", Markets: []string{"EU"}, Categories: []string{"Crustaceans"}, ValidFrom: "2025-11-12", ValidTo: "2027-11-11"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutRequirement(Requirement{Destination: "EU", Category: "Crustaceans", Tests: []TestReq{{Name: "Antibiotic residues", MaxAgeDays: ip(15), TurnaroundDays: ip(5)}}, Source: "importer's letter", CheckedOn: "2027-02-01", Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	c, _, err := b.PutConsignment(Consignment{Ref: "EXP-01", EstablishmentID: e.ID, Destination: "EU", Category: "crustaceans", NetGrams: 10_000_000, Packages: 1000, InvoiceNo: "INV/26-27/041", ShipmentDate: "2027-03-20"})
	if err != nil {
		t.Fatal(err)
	}
	return b, c
}

func pass(t *testing.T, b *Book, c Consignment, sampled Date) TestResult {
	t.Helper()
	r, err := b.AddResult(c.ID, TestResult{Test: "antibiotic residues", SampledOn: sampled, ReportOn: sampled.AddDays(4), Lab: "EIA Kochi", LabOK: true, ReportNo: "L-77", ReportRef: "inv 26-27 041", Outcome: Pass}, now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func blocks(v Verdict) string {
	var s []string
	for _, f := range v.Findings {
		if f.Level == "block" {
			s = append(s, f.Text)
		}
	}
	return strings.Join(s, " | ")
}

func TestReadyWhenEverythingRecordedIsInOrder(t *testing.T) {
	b, c := fixture(t)
	pass(t, b, c, "2027-03-10")
	v, _ := b.Evaluate(c.ID)
	if !v.Ready || v.Draft {
		t.Fatalf("expected ready, blocks: %s", blocks(v))
	}
	// window: earliest 20 Mar - 15 = 5 Mar; latest 20 Mar - 5 - 2 = 13 Mar
	if v.Tests[0].EarliestDraw != "2027-03-05" || v.Tests[0].LatestDraw != "2027-03-13" {
		t.Fatalf("window %s..%s", v.Tests[0].EarliestDraw, v.Tests[0].LatestDraw)
	}
}

// Mislead 1: an approval valid today but lapsed by the shipment date, or with
// no expiry recorded, or not covering the market.
func TestApprovalIsJudgedOnTheShipmentDate(t *testing.T) {
	b, c := fixture(t)
	pass(t, b, c, "2027-03-10")
	e := b.Establishments[0]
	e.ValidTo = "2027-03-19" // valid "today" (1 March) but not on 20 March
	if _, err := b.PutEstablishment(e); err != nil {
		t.Fatal(err)
	}
	v, _ := b.Evaluate(c.ID)
	if v.Ready || !strings.Contains(blocks(v), "expired on 2027-03-19") {
		t.Fatalf("lapsed approval passed: %s", blocks(v))
	}
	e.ValidTo = "2027-03-20" // valid through its last day
	b.PutEstablishment(e)
	if v, _ := b.Evaluate(c.ID); !v.Ready {
		t.Fatalf("approval valid through shipment day refused: %s", blocks(v))
	}
	e.ValidTo = ""
	b.PutEstablishment(e)
	if v, _ := b.Evaluate(c.ID); v.Ready || !strings.Contains(blocks(v), "no expiry date") {
		t.Fatalf("unknown expiry read as valid: %s", blocks(v))
	}
	e.ValidTo, e.Markets = "2027-11-11", []string{"USA"}
	b.PutEstablishment(e)
	if v, _ := b.Evaluate(c.ID); v.Ready || !strings.Contains(blocks(v), "does not list EU") {
		t.Fatalf("market not on approval passed: %s", blocks(v))
	}
	e.Markets, e.Categories = []string{"E.U."}, []string{"Finfish"}
	b.PutEstablishment(e)
	if v, _ := b.Evaluate(c.ID); v.Ready || !strings.Contains(blocks(v), "product categories") {
		t.Fatalf("category not on approval passed: %s", blocks(v))
	}
}

// Mislead 2: no recorded requirement must never read as "no tests needed",
// and an unconfirmed one keeps the application a draft.
func TestMissingOrUnconfirmedRequirementBlocks(t *testing.T) {
	b, c := fixture(t)
	pass(t, b, c, "2027-03-10")
	c.Destination = "Japan"
	b.Establishments[0].Markets = append(b.Establishments[0].Markets, "Japan")
	b.PutConsignment(c)
	v, _ := b.Evaluate(c.ID)
	if v.Ready || !strings.Contains(blocks(v), "not the same as needing none") {
		t.Fatalf("missing requirement read as clear: %s", blocks(v))
	}
	r, _ := b.AddPreset("eu-cephalopods")
	if r.Confirmed {
		t.Fatal("a preset must arrive unconfirmed")
	}
	if _, err := b.PutRequirement(Requirement{ID: r.ID, Destination: r.Destination, Category: r.Category, Tests: r.Tests, Confirmed: true}); err == nil {
		t.Fatal("confirmed a requirement with no source or date")
	}
	b.Requirements[0].Confirmed = false
	c.Destination = "EU"
	b.PutConsignment(c)
	if v, _ := b.Evaluate(c.ID); v.Ready || !v.Draft {
		t.Fatal("unconfirmed requirement did not keep the draft stamp")
	}
}

// Mislead 3: a pending, failed, stale or wrong-consignment result counted as done.
func TestResultsAreJudgedAgainstTheCurrentShipmentDate(t *testing.T) {
	b, c := fixture(t)
	pass(t, b, c, "2027-03-10")
	c.ShipmentDate = "2027-04-10" // the ship slipped: the sample is now 31 days old
	b.PutConsignment(c)
	v, _ := b.Evaluate(c.ID)
	if v.Ready || v.Tests[0].State != "stale" {
		t.Fatalf("old sample still counted: %s", blocks(v))
	}
	c.ShipmentDate = "2027-03-08" // moved earlier: sample drawn after shipment
	b.PutConsignment(c)
	if v, _ := b.Evaluate(c.ID); v.Tests[0].State != "stale" {
		t.Fatalf("sample after shipment counted: %s", v.Tests[0].Text)
	}
}

func TestFailStandsAndOnlyACorrectionReplacesIt(t *testing.T) {
	b, c := fixture(t)
	bad, err := b.AddResult(c.ID, TestResult{Test: "Antibiotic residues", SampledOn: "2027-03-09", ReportOn: "2027-03-12", Lab: "EIA", LabOK: true, ReportNo: "L-70", ReportRef: c.InvoiceNo, Outcome: Fail}, now)
	if err != nil {
		t.Fatal(err)
	}
	pass(t, b, c, "2027-03-10") // a retest pass does not undo the fail
	if v, _ := b.Evaluate(c.ID); v.Ready || v.Tests[0].State != "fail" {
		t.Fatalf("retest hid a fail: %v", v.Tests[0])
	}
	if _, err := b.AddResult(c.ID, TestResult{Test: "Antibiotic residues", SampledOn: "2027-03-09", ReportOn: "2027-03-12", LabOK: true, Outcome: Pass, Supersedes: bad.ID}, now); err == nil {
		t.Fatal("a correction without a reason was accepted")
	}
	if _, err := b.AddResult(c.ID, TestResult{Test: "Antibiotic residues", SampledOn: "2027-03-09", ReportOn: "2027-03-12", Lab: "EIA", LabOK: true, ReportNo: "L-70", ReportRef: c.InvoiceNo, Outcome: Pass, Supersedes: bad.ID, Reason: "typed fail for pass; report L-70 reads conforming"}, now); err != nil {
		t.Fatal(err)
	}
	if v, _ := b.Evaluate(c.ID); !v.Ready {
		t.Fatalf("corrected result still blocks: %s", blocks(v))
	}
	if _, err := b.AddResult(c.ID, TestResult{Test: "x", SampledOn: "2027-03-09", Outcome: Pending, Supersedes: bad.ID, Reason: "again"}, now); err == nil {
		t.Fatal("corrected the same entry twice")
	}
	if len(b.Consignments[0].Results) != 3 {
		t.Fatal("the original entries must stay on the register")
	}
}

func TestPendingWrongLabAndWrongReportRefBlock(t *testing.T) {
	cases := []struct {
		name string
		r    TestResult
		want string
	}{
		{"pending", TestResult{Outcome: Pending, LabOK: true, ReportRef: "INV/26-27/041"}, "pending"},
		{"lab", TestResult{Outcome: Pass, ReportOn: "2027-03-12", LabOK: false, ReportRef: "INV/26-27/041"}, "lab"},
		{"ref", TestResult{Outcome: Pass, ReportOn: "2027-03-12", LabOK: true, ReportRef: "INV/26-27/040"}, "ref"},
	}
	for _, tc := range cases {
		b, c := fixture(t)
		tc.r.Test, tc.r.SampledOn = "Antibiotic residues", "2027-03-10"
		if _, err := b.AddResult(c.ID, tc.r, now); err != nil {
			t.Fatal(err)
		}
		v, _ := b.Evaluate(c.ID)
		if v.Ready || v.Tests[0].State != tc.want {
			t.Errorf("%s: state %s ready %v", tc.name, v.Tests[0].State, v.Ready)
		}
	}
}

// Replay order: a correction recorded "before" its original in the slice
// gives the same current set.
func TestCurrentResultsIgnoreRecordingOrder(t *testing.T) {
	a := TestResult{ID: "T1", Test: "x", SampledOn: "2027-01-02", Outcome: Fail}
	fix := TestResult{ID: "T2", Test: "x", SampledOn: "2027-01-02", Outcome: Pass, Supersedes: "T1"}
	for _, order := range [][]TestResult{{a, fix}, {fix, a}} {
		cur := CurrentResults(order)
		if len(cur) != 1 || cur[0].ID != "T2" {
			t.Fatalf("order %v gave %v", order, cur)
		}
	}
}

// Mislead 4: the application must not pass for the official form, and must
// be stamped DRAFT while anything blocks.
func TestApplicationIsStampedAndLabelledAsOwnLayout(t *testing.T) {
	b, c := fixture(t)
	text, _ := b.Application(c.ID, "2027-03-01")
	if !strings.HasPrefix(text, "DRAFT") || !strings.Contains(text, "WHAT STOPS THIS APPLICATION") {
		t.Fatalf("not stamped draft:\n%s", text)
	}
	if !strings.Contains(text, "THIS TOOL'S OWN WORKING LAYOUT") || strings.Contains(strings.ToLower(text), "health certificate no") {
		t.Fatal("layout notice missing")
	}
	pass(t, b, c, "2027-03-10")
	text, _ = b.Application(c.ID, "2027-03-01")
	if !strings.HasPrefix(text, "READY TO APPLY - from what was recorded") || strings.Contains(text, "DRAFT") {
		t.Fatalf("ready application wrong:\n%s", text)
	}
	if !strings.Contains(text, "10,000.000 kg") || !strings.Contains(text, "1,000") || strings.Contains(strings.ToLower(text), "compliant") {
		t.Fatalf("quantities or wording wrong:\n%s", text)
	}
}

// Mislead 5: shipping bill typed two ways, quantity mismatch, retrospective
// certificate, and a correction leaving the old entry counted.
func TestCertificateRegister(t *testing.T) {
	b, c := fixture(t)
	cert, problems, err := b.RecordCertificate(Certificate{ConsignmentID: c.ID, CertNo: "EIA/KOC/HC/0091", Authority: "EIC", IssuedOn: "2027-03-21", DocKind: ShippingBill, DocNo: "SB 7654321", NetGrams: 9_990_000, Packages: 1000}, now)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(problems, " ")
	if !strings.Contains(joined, "retrospectively") || !strings.Contains(joined, "9,990.000 kg") {
		t.Fatalf("problems not flagged: %v", problems)
	}
	if l := b.FindByDocument("sb-7654321"); len(l.Matches) != 1 {
		t.Fatalf("folded lookup missed: %+v", l)
	}
	if l := b.FindByDocument("7654321"); len(l.Matches) != 0 || len(l.LookAlikes) != 1 || !strings.Contains(l.Message, "NO certificate") {
		t.Fatalf("look-alike not shown beside a miss: %+v", l)
	}
	if _, _, err := b.RecordCertificate(Certificate{ConsignmentID: c.ID, CertNo: "eia kocHC0091", Authority: "EIC", IssuedOn: "2027-03-20", DocKind: ShippingBill, DocNo: "SB7654321", NetGrams: 10_000_000, Packages: 1000}, now); err == nil {
		t.Fatal("the same certificate number was recorded twice")
	}
	fixed, problems, err := b.RecordCertificate(Certificate{ConsignmentID: c.ID, CertNo: "EIA/KOC/HC/0091", Authority: "EIC", IssuedOn: "2027-03-20", DocKind: ShippingBill, DocNo: "SB7654321", NetGrams: 10_000_000, Packages: 1000, Supersedes: cert.ID, Reason: "typed the wrong date and weight"}, now)
	if err != nil || len(problems) != 0 {
		t.Fatalf("correction: %v %v", err, problems)
	}
	cur := b.CurrentCertificates()
	if len(cur) != 1 || cur[0].ID != fixed.ID || len(b.Certificates) != 2 {
		t.Fatalf("correction left the old entry counting: %+v", cur)
	}
	if l := b.FindByDocument("SB7654321"); len(l.Matches) != 1 || len(l.Replaced) != 1 {
		t.Fatalf("lookup should show one current and one replaced: %+v", l)
	}
	// trap 24: editing the consignment's weight names the certificate still at the old figure
	c.NetGrams = 12_000_000
	_, warn, _ := b.PutConsignment(c)
	if len(warn) != 1 || !strings.Contains(warn[0], "EIA/KOC/HC/0091") {
		t.Fatalf("no warning about the certificate at the old figure: %v", warn)
	}
	// the snapshot keeps what the certificate was checked against
	if b.CurrentCertificates()[0].Snapshot.NetGrams != 10_000_000 {
		t.Fatal("snapshot was rewritten by an edit")
	}
	if err := b.DeleteConsignment(c.ID); err == nil {
		t.Fatal("deleted a consignment with a certificate")
	}
}

func TestShippedWithoutCertificate(t *testing.T) {
	b, c := fixture(t)
	if got := b.WithoutCertificate("2027-03-19"); len(got) != 0 {
		t.Fatalf("not yet due: %v", got)
	}
	got := b.WithoutCertificate("2027-03-22")
	if len(got) != 1 || got[0].Ref != c.Ref || got[0].DaysPast != 2 {
		t.Fatalf("shipped without certificate not listed: %v", got)
	}
}

func TestApprovalsBoard(t *testing.T) {
	b, _ := fixture(t)
	b.PutEstablishment(Establishment{Name: "No date", Country: Philippines, Authority: "BFAR", ApprovalNo: "PH-1"})
	b.PutEstablishment(Establishment{Name: "Lapsed", Country: India, Authority: "EIC", ApprovalNo: "999", ValidTo: "2027-01-01"})
	rows := b.Approvals("2027-09-20")
	if rows[0].Status != "expired" || rows[1].Status != "unknown" || rows[2].Status != "renew" {
		t.Fatalf("order/status wrong: %s %s %s", rows[0].Status, rows[1].Status, rows[2].Status)
	}
	if _, err := b.PutEstablishment(Establishment{Name: "Dup", Country: India, Authority: "EIC", ApprovalNo: " 1234 "}); err == nil {
		t.Fatal("duplicate approval number accepted")
	}
}

// Mislead 6: the Philippine screen never says "allowed".
func TestSpeciesScreen(t *testing.T) {
	yes := func(s ScreenInput) ScreenInput { s.Coral, s.CITESI = "no", "no"; return s }
	cases := []struct {
		species string
		in      ScreenInput
		want    string
		blocks  bool
	}{
		{"Charonia tritonis", yes(ScreenInput{}), ScreenBanned, true},
		{"Triton trumpet", yes(ScreenInput{}), ScreenBanned, true},
		{"Tritonia festiva", yes(ScreenInput{}), ScreenAskBFAR, true}, // a different genus: not matched to triton
		{"Cassis cornuta", yes(ScreenInput{ClearanceRef: "X"}), ScreenBanned, true},
		{"Tridacna gigas", yes(ScreenInput{}), ScreenBanned, true},
		{"Tridacna crocea", yes(ScreenInput{}), ScreenBanned, true},
		{"Placuna placenta", yes(ScreenInput{}), ScreenSize, true},
		{"Placuna placenta", yes(ScreenInput{SizeMM: 79}), ScreenSize, true},
		{"Placuna placenta", yes(ScreenInput{SizeMM: 80}), ScreenSizeMet, true},
		{"Placuna placenta", yes(ScreenInput{SizeMM: 80, ClearanceRef: "ECC-1"}), ScreenSizeMet, false},
		{"Pinctada maxima", yes(ScreenInput{SizeMM: 150, SizeInside: true, ClearanceRef: "E"}), ScreenSizeMet, false},
		{"Pinctada maxima", yes(ScreenInput{SizeMM: 150, ClearanceRef: "E"}), ScreenSize, true},
		{"Thunnus albacares", yes(ScreenInput{}), ScreenAskBFAR, true},
		{"Thunnus albacares", yes(ScreenInput{ClearanceRef: "ECC-9"}), ScreenAskBFAR, false},
		{"Thunnus albacares", ScreenInput{}, ScreenQuestion, true},
		{"Anything", ScreenInput{Coral: "yes", CITESI: "no"}, ScreenBanned, true},
		{"Anything", ScreenInput{Coral: "no", CITESI: "yes", ClearanceRef: "X"}, ScreenBanned, true},
	}
	for _, tc := range cases {
		got := ScreenSpecies(tc.species, tc.in)
		if got.Outcome != tc.want || got.Blocks != tc.blocks {
			t.Errorf("%s %+v: got %s blocks=%v (%s)", tc.species, tc.in, got.Outcome, got.Blocks, got.Message)
		}
		if strings.Contains(strings.ToLower(got.Message), "allowed") {
			t.Errorf("%s: the screen said allowed: %s", tc.species, got.Message)
		}
	}
}

func TestScreenRunsOnlyForBFARConsignments(t *testing.T) {
	b, c := fixture(t)
	if v, _ := b.Evaluate(c.ID); v.Screen != nil {
		t.Fatal("screen ran for an Indian consignment")
	}
	e, _ := b.PutEstablishment(Establishment{Name: "Visayas Shell", Country: Philippines, Authority: "BFAR", ApprovalNo: "BFAR-9", Markets: []string{"EU"}, ValidTo: "2028-01-01"})
	c2, _, err := b.PutConsignment(Consignment{Ref: "PH-1", EstablishmentID: e.ID, Destination: "EU", Category: "Crustaceans", Species: "Cassis cornuta", NetGrams: 1000, Packages: 1, ShipmentDate: "2027-05-01", Screen: ScreenInput{Coral: "no", CITESI: "no"}})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := b.Evaluate(c2.ID); v.Screen == nil || v.Screen.Outcome != ScreenBanned || v.Ready {
		t.Fatal("banned species did not hard-stop the consignment")
	}
}

// Trap 25: commas only as well-formed grouping.
func TestParseKg(t *testing.T) {
	ok := map[string]int64{"10000": 10_000_000, "10,000": 10_000_000, "1,00,000": 100_000_000, "100,000": 100_000_000, "1,000,000.5": 1_000_000_500, "12,34,567.125": 1_234_567_125, "0.001": 1, ".5": 500, "2.25": 2250}
	for in, want := range ok {
		got, err := ParseKg(in)
		if err != nil || got != want {
			t.Errorf("ParseKg(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1,0000", "123,45,678", "12,345,67", "1.2345", "-5", "abc", "", "1.2.3", ",100"} {
		if _, err := ParseKg(in); !errors.Is(err, ErrNumber) {
			t.Errorf("ParseKg(%q) accepted", in)
		} else if in != "" && !strings.Contains(err.Error(), in) {
			t.Errorf("ParseKg(%q) error does not say what was typed: %v", in, err)
		}
	}
	if n, err := ParseCount("1,200"); err != nil || n != 1200 {
		t.Fatal("ParseCount grouping")
	}
	if _, err := ParseCount("12.5"); err == nil {
		t.Fatal("ParseCount accepted a fraction")
	}
	if FormatKg(12_500_250) != "12,500.250 kg" || FormatKg(5) != "0.005 kg" {
		t.Fatal(FormatKg(12_500_250))
	}
}

func TestDatesAndKeys(t *testing.T) {
	if _, err := ParseDate("2027-02-30"); err == nil {
		t.Fatal("impossible date accepted")
	}
	if d, _ := ParseDate(" 2027-02-28 "); d.AddDays(1) != "2027-03-01" {
		t.Fatal("AddDays")
	}
	if Date("2027-03-01").DaysUntil("2027-03-20") != 19 {
		t.Fatal("DaysUntil")
	}
	if Key("SB 12/345") != Key("sb-12345") {
		t.Fatal("Key folding")
	}
}

// Review: a result or certificate dated after the moment of entry has not
// happened yet and must not count.
func TestFutureResultOrCertificateRefused(t *testing.T) {
	b, c := fixture(t)
	early := "2027-03-08T23:30:00+05:30" // still 8 March in India
	if _, err := b.AddResult(c.ID, TestResult{Test: "Antibiotic residues", SampledOn: "2027-03-09", Outcome: Pending}, early); err == nil || !strings.Contains(err.Error(), "after today") {
		t.Fatalf("future sample date accepted: %v", err)
	}
	if _, err := b.AddResult(c.ID, TestResult{Test: "Antibiotic residues", SampledOn: "2027-03-05", ReportOn: "2027-03-09", LabOK: true, ReportRef: c.InvoiceNo, Outcome: Pass}, early); err == nil {
		t.Fatal("a pass with a report dated tomorrow was accepted")
	}
	if _, err := b.AddResult(c.ID, TestResult{Test: "Antibiotic residues", SampledOn: "2027-03-05", ReportOn: "2027-03-08", LabOK: true, ReportRef: c.InvoiceNo, Outcome: Pass}, early); err != nil {
		t.Fatalf("a report dated today was refused: %v", err)
	}
	if _, _, err := b.RecordCertificate(Certificate{ConsignmentID: c.ID, CertNo: "HC-9", Authority: "EIC", IssuedOn: "2027-03-09", DocKind: ShippingBill, DocNo: "SB 1", NetGrams: 10_000_000, Packages: 1000}, early); err == nil {
		t.Fatal("a certificate dated tomorrow was recorded as issued")
	}
	if _, _, err := b.RecordCertificate(Certificate{ConsignmentID: c.ID, CertNo: "HC-9", Authority: "", IssuedOn: "2027-03-08", DocKind: ShippingBill, DocNo: "SB 1", NetGrams: 10_000_000, Packages: 1000}, early); err == nil || !strings.Contains(err.Error(), "choose") {
		t.Fatalf("empty authority should say what to do: %v", err)
	}
}

// Review: moving the shipment date before a recorded certificate's issue date
// makes it retrospective; the consignment, the register and the edit must say so.
func TestShipmentDateMovedBeforeCertificateBlocks(t *testing.T) {
	b, c := fixture(t)
	pass(t, b, c, "2027-03-10")
	if _, problems, err := b.RecordCertificate(Certificate{ConsignmentID: c.ID, CertNo: "HC-1", Authority: "EIC", IssuedOn: "2027-03-19", DocKind: ShippingBill, DocNo: "SB 5", NetGrams: 10_000_000, Packages: 1000}, now); err != nil || len(problems) != 0 {
		t.Fatalf("clean certificate: %v %v", err, problems)
	}
	if v, _ := b.Evaluate(c.ID); !v.Ready {
		t.Fatalf("clean case should be ready: %s", blocks(v))
	}
	c.ShipmentDate = "2027-03-17" // the vessel was brought forward
	_, warn, err := b.PutConsignment(c)
	if err != nil || len(warn) != 1 || !strings.Contains(warn[0], "retrospectively") {
		t.Fatalf("edit did not warn: %v %v", err, warn)
	}
	if v, _ := b.Evaluate(c.ID); v.Ready || !strings.Contains(blocks(v), "HC-1 is dated 2027-03-19, after the shipment date 2027-03-17") {
		t.Fatalf("retrospective certificate did not block: %s", blocks(v))
	}
	cert := b.CurrentCertificates()[0]
	if p := strings.Join(CertificateProblems(cert, b.CurrentCertificates(), "2027-03-17"), " "); !strings.Contains(p, "now on the consignment") {
		t.Fatalf("register does not flag it: %q", p)
	}
}
