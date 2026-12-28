package hc

// Every rule, figure and starter list this tool uses is in this one file, each
// with the document it came from. Where a figure is a planning convention of
// this tool and not a rule of any authority, it says so.

// Source is a document a rule was read from.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Read  string `json:"read"` // when this tool's author read it
}

// SrcEIC is the EIC's executive instructions for fish and fishery products.
// It is the 2012 issue: the EU regulations it names have since been replaced,
// so everything taken from it is labelled "check current rules".
var SrcEIC = Source{
	Title: "EIC, Executive Instructions for Approval and Monitoring of Fish & Fishery Products for Export, Document EIC/F&FP/Ex.Inst./March/2012/Issue 4",
	URL:   "https://www.eicindia.gov.in/WebApp1/resources/PDF/Exec_Inst_F-n-FP.pdf",
	Read:  "2026-12-29",
}

// SrcBFAR is BFAR's summary of export regulations, uploaded June 2021. Orders
// changed after that may be missing from it.
var SrcBFAR = Source{
	Title: "BFAR, Summary of Export Regulations (uploaded June 2021)",
	URL:   "https://www.bfar.da.gov.ph/wp-content/uploads/2021/06/Summary-of-Export-Regulations.pdf",
	Read:  "2026-12-29",
}

// SrcRA10654 is the 2015 amendment of the Philippine Fisheries Code.
var SrcRA10654 = Source{
	Title: "Republic Act No. 10654 (2015), amending RA 8550, the Philippine Fisheries Code",
	URL:   "https://lawphil.net/statutes/repacts/ra2015/ra_10654_2015.html",
	Read:  "2026-12-22",
}

// SrcECCAS is the news report of BFAR's online export clearance system.
var SrcECCAS = Source{
	Title: "GMA News: BFAR launches digital export clearance system (4 December 2026)",
	URL:   "https://www.gmanetwork.com/news/money/economy/1012133/bfar-launches-digital-export-clearance-system/story/",
	Read:  "2026-12-22",
}

// Defaults for the settings the owner can change.
const (
	// DefaultRenewalLeadDays: EIC 2012 instructions, clause 5.1 - an approved
	// facility applies for renewal at least 60 days before its approval expires.
	DefaultRenewalLeadDays = 60
	// DefaultApplicationLeadDays: this tool's own planning convention, not a
	// rule: days kept between the last lab result and the shipment for the
	// application to be filed and the certificate issued. Set your office's figure.
	DefaultApplicationLeadDays = 2
)

// Country codes of the exporting side.
const (
	India       = "IN"
	Philippines = "PH"
)

// Authorities that issue export health certificates in the two markets.
var Authorities = []struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Country string `json:"country"`
}{
	{"EIC", "Export Inspection Council / Export Inspection Agency (EIA)", India},
	{"BFAR", "Bureau of Fisheries and Aquatic Resources (BFAR)", Philippines},
	{"FDA-PH", "Food and Drug Administration Philippines (FDA)", Philippines},
	{"OTHER", "Another authority (name it in the note)", ""},
}

// AuthorityKnown says whether code is one of Authorities.
func AuthorityKnown(code string) bool {
	for _, a := range Authorities {
		if a.Code == code {
			return true
		}
	}
	return false
}

// Rule is one sourced statement the readiness check relies on.
type Rule struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Source Source `json:"source"`
	Where  string `json:"where"`
	Check  bool   `json:"check"` // true: old or second-hand source, confirm before relying on it
}

// Rules are the statements readiness findings point at.
var Rules = map[string]Rule{
	"approval-valid": {"approval-valid", "A health certificate is issued only for products processed in an establishment holding a valid approval number.", SrcEIC, "clause 15.2.1.2 (ii)", true},
	"approval-renew": {"approval-renew", "An approved facility applies for renewal at least 60 days before its approval expires; approval normally runs two years.", SrcEIC, "clauses 3 and 5.1", true},
	"hc-not-retro":   {"hc-not-retro", "A health certificate for the EU is issued before or on the day of shipment and cannot be issued retrospectively.", SrcEIC, "clause 15.2.1.1 (1)", true},
	"test-per-lot":   {"test-per-lot", "Consignment-wise test reports go with the application, and the lab writes the consignment's invoice, proforma invoice or purchase order number on the report.", SrcEIC, "clause 15.2.1.2 (iii)", true},
	"test-lab-in":    {"test-lab-in", "Pre-shipment tests are done at EIA laboratories or EIC-approved laboratories.", SrcEIC, "clause 15.2.1.2 (iii)-(iv)", true},
	"test-lab-ph":    {"test-lab-ph", "Fish products are put to the product tests the importing country requires, at a BFAR laboratory or an accredited laboratory, and the result is the basis of the health certificate (FAO 210, 2001).", SrcBFAR, "FAO No. 210", true},
	"ph-approved":    {"ph-approved", "Products for the EU are dispatched only from approved and inspected establishments, with an official health certificate (FAO 228, 2008).", SrcBFAR, "FAO No. 228", true},
	"ph-clearance":   {"ph-clearance", "BFAR export commodity clearance is applied for online since 4 December 2026.", SrcECCAS, "", false},
	"ph-species":     {"ph-species", "RA 8550 as amended by RA 10654, and BFAR's shell orders, ban or limit the export of named species.", SrcRA10654, "", false},
	"requirement":    {"requirement", "Which tests a certificate needs is set by the destination and the certifying authority. This tool knows only the requirements you have recorded.", Source{}, "", false},
}

// DocumentsIN is what the EIC 2012 instructions list to go with an application
// for a health certificate for fishery products (clause 15.2.1.2 (i)).
var DocumentsIN = []string{
	"The fee per certificate (amount: ask your EIA office; this tool prints no fee)",
	"Pink copy of the Certificate for Export (CFE) for the consignment",
	"Test certificate for antibiotics / cadmium, if applicable",
	"Invoice and packing list for the consignment",
	"Processor's declaration on letterhead of additives, preservatives, colours, spices and other chemicals used",
	"A copy of the carton label, if applicable",
	"Pre-harvest test report, if applicable",
}

// DocumentsPH is what BFAR's summary of FAO 210 and FGMO No. 2 lists.
var DocumentsPH = []string{
	"BFAR export commodity clearance (online since 4 December 2026)",
	"Product test results required by the importing country, from a BFAR or accredited laboratory",
	"Proof the processing establishment is BFAR-certified (SSOP and HACCP)",
	"Export declaration and invoice",
	"Certificate of inspection, where BFAR asks for it",
}

// Preset is a starter requirement taken from a named document. It is loaded
// only when the owner asks for it, and arrives unconfirmed.
type Preset struct {
	Key         string    `json:"key"`
	Destination string    `json:"destination"`
	Category    string    `json:"category"`
	Tests       []TestReq `json:"tests"`
	Source      string    `json:"source"`
}

// Presets carries only what the EIC 2012 instructions name for the EU. No lab
// turnaround or sample age is given there, so those are left for the owner.
var Presets = []Preset{
	{Key: "eu-crustaceans", Destination: "EU", Category: "Crustaceans",
		Tests:  []TestReq{{Name: "Antibiotic residues: chloramphenicol, nitrofuran metabolites, tetracycline, oxytetracycline, chlortetracycline"}},
		Source: SrcEIC.Title + ", clause 15.2.1.2 (iii) - " + SrcEIC.URL},
	{Key: "eu-aquaculture", Destination: "EU", Category: "Aquaculture products",
		Tests:  []TestReq{{Name: "Antibiotic residues: chloramphenicol, nitrofuran metabolites, tetracycline, oxytetracycline, chlortetracycline"}},
		Source: SrcEIC.Title + ", clause 15.2.1.2 (iii) - " + SrcEIC.URL},
	{Key: "eu-cephalopods", Destination: "EU", Category: "Cephalopods",
		Tests:  []TestReq{{Name: "Cadmium"}},
		Source: SrcEIC.Title + ", clause 15.2.1.2 (iv) - " + SrcEIC.URL},
}

// ---------- Philippine species screen ----------

// SpeciesRule is one species or group the BFAR summary or RA 10654 names.
type SpeciesRule struct {
	Match   []string `json:"match"`   // lower-case names; matches when the typed name starts with these whole words
	Label   string   `json:"label"`   // as the order names it
	Banned  bool     `json:"banned"`  // hard stop
	MinMM   int      `json:"minMM"`   // minimum size, outside / diameter measurement, mm; 0 = none
	MinInMM int      `json:"minInMM"` // minimum size, inside measurement, mm; 0 = none
	Basis   string   `json:"basis"`
	Source  Source   `json:"source"`
}

// SpeciesRules: coral and CITES Appendix I are asked as yes/no questions in
// the screen, because no list of species is complete enough to ship.
var SpeciesRules = []SpeciesRule{
	{Match: []string{"triton", "charonia"}, Label: "Triton shells (genus Triton / Charonia)", Banned: true, Basis: "FAO 158 (1986)", Source: SrcBFAR},
	{Match: []string{"cassis", "helmet shell"}, Label: "Helmet shells (genus Cassis)", Banned: true, Basis: "FAO 158 (1986)", Source: SrcBFAR},
	{Match: []string{"tridacna gigas"}, Label: "Giant clam Tridacna gigas (wild)", Banned: true, Basis: "FAO 168 (1990)", Source: SrcBFAR},
	{Match: []string{"tridacna derasa"}, Label: "Giant clam Tridacna derasa (wild)", Banned: true, Basis: "FAO 168 (1990)", Source: SrcBFAR},
	{Match: []string{"hippopus porcellanus"}, Label: "Giant clam Hippopus porcellanus (wild)", Banned: true, Basis: "FAO 168 (1990)", Source: SrcBFAR},
	{Match: []string{"tridacna crocea"}, Label: "Giant clam Tridacna crocea", Banned: true, Basis: "FAO 168-2 (1996) suspended FAO 168-1, which had permitted its export", Source: SrcBFAR},
	{Match: []string{"placuna placenta", "capiz", "kapis"}, Label: "Capiz (Placuna placenta)", MinMM: 80, Basis: "FAO 157 (1986): not gathered below 80 mm diameter", Source: SrcBFAR},
	{Match: []string{"pinctada maxima", "gold lip", "goldlip"}, Label: "Gold-lip mother-of-pearl (Pinctada maxima)", MinMM: 190, MinInMM: 140, Basis: "FAO 11 (1935): 19 cm outside or 14 cm inside", Source: SrcBFAR},
	{Match: []string{"pinctada margaritifera", "black lip", "blacklip"}, Label: "Black-lip mother-of-pearl (Pinctada margaritifera)", MinMM: 110, MinInMM: 90, Basis: "FAO 11 (1935): 11 cm outside or 9 cm inside", Source: SrcBFAR},
	{Match: []string{"trochus maximus"}, Label: "Rough top shell (Trochus maximus)", MinMM: 75, Basis: "FAO 11 (1935): 7.5 cm diameter", Source: SrcBFAR},
	{Match: []string{"trochus noduliferus"}, Label: "Hirose (Trochus noduliferus)", MinMM: 50, Basis: "FAO 11 (1935): 5 cm", Source: SrcBFAR},
	{Match: []string{"turbo marmoratus", "green snail"}, Label: "Green snail (Turbo marmoratus)", MinMM: 90, Basis: "FAO 11 (1935): 9 cm", Source: SrcBFAR},
	// The 2021 summary prints the Trochus niloticus minimum as "80cm", which is
	// not a believable shell size. The tool ships no figure for it: ask BFAR.
}
