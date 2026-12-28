# Export Health Certificate & Inspection Organizer (EIC/EIA, BFAR/FDA)

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, free and open-source tools for micro and small businesses in India and the Philippines.
Explainer: https://sreenivas-sadhu-prabhakara.github.io/export-health-certificate-inspection/

A single-binary, offline tool that keeps the paperwork behind an export health certificate in one book on your own machine:

- **Establishment approvals.** It keeps each plant's approval number, the markets and product categories it covers, and its validity. Approvals are judged on each consignment's **shipment date**. An approval with no expiry date recorded is never shown as valid, and you are warned inside your renewal window.
- **The pre-shipment sampling schedule.** For each test the destination asks for, it gives the earliest and latest day to draw the sample, worked back from the shipment date using the sample age limit, the lab's turnaround and your application lead. A result blocks the application if it is pending, failed, drawn too early or after shipment, from a lab not marked as accepted, or quotes another invoice number.
- **The health-certificate application per consignment.** It prints a summary with a documents checklist. The summary is stamped **DRAFT** with the reasons until nothing recorded stops it. You can print it or download it as text.
- **Issued certificates stored against each shipping bill or export declaration.** The register is append-only, and corrections supersede the original entry. Lookups ignore case, spaces and punctuation and show look-alike numbers. The tool flags a quantity that differs from the consignment, a certificate dated after shipment (also when the shipment date is later moved before it, which then blocks the consignment), a document number reused on another consignment, and consignments whose shipment date has come with no certificate. A lab result or certificate dated after today is refused: it is recorded once it has happened.
- **A Philippine species screen** for BFAR consignments, as RA 8550 as amended by RA 10654 and BFAR's shell orders require. It hard-stops on coral, CITES Appendix I species, triton and helmet shells and the named giant clams, and asks for a size where a minimum exists. Anything else gets "ask BFAR", never "allowed".

Related Open MSME tools: Phytosanitary & Fumigation Organizer (MSME-175), PH Export Clearance Navigator (MSME-169), One-Entry Export Document Set (MSME-024), HS & AHTN Code Finder (MSME-164).

## Who it's for

Exporters and processors of fish, marine, dairy, egg, honey and processed animal products. In India they need a health certificate from the Export Inspection Council / Export Inspection Agencies under the Export (Quality Control and Inspection) Act, 1963. In the Philippines they need one from BFAR or FDA.

## How it could mislead you, and what it does about it

| Risk | What the tool does | Test |
|---|---|---|
| The approval is valid today but lapses before shipment, or does not cover the market or category | Judged on the shipment date, valid through its last day. A missing expiry date blocks. The market and category are matched with case and punctuation ignored | `TestApprovalIsJudgedOnTheShipmentDate` |
| No requirement recorded reads as "no tests needed" | Blocked with "not in this tool's data … not the same as needing none". An unconfirmed requirement keeps the application DRAFT, and confirming one needs a source and a date | `TestMissingOrUnconfirmedRequirementBlocks` |
| A stale, pending, failed or wrong-consignment result counts as done | Re-judged against the current shipment date on every read. A fail stands unless a correction (with a reason) replaces it, and a retest does not hide it. The invoice number on the report must match | `TestResultsAreJudgedAgainstTheCurrentShipmentDate`, `TestFailStandsAndOnlyACorrectionReplacesIt`, `TestPendingWrongLabAndWrongReportRefBlock`, `TestCurrentResultsIgnoreRecordingOrder` |
| The printed application passes for the official form | The layout lives in one file (`internal/hc/layout.go`) and is labelled on every print as the tool's own layout. It is stamped DRAFT while anything blocks, and never says "compliant" | `TestApplicationIsStampedAndLabelledAsOwnLayout` |
| A shipping bill typed another way reads "no certificate"; a corrected certificate still counts; a quantity mismatch passes | Lookups ignore case and punctuation and show look-alikes. A correction supersedes the original, which stays visible. Each entry snapshots the consignment and approval. Editing a consignment names the certificates still at the old figure | `TestCertificateRegister`, `TestShippedWithoutCertificate` |
| A PH species not in the data reads as allowed | No "allowed" outcome exists. Unknown species get "ask BFAR" and block until a BFAR clearance reference is recorded. Banned species stay blocked even with one | `TestSpeciesScreen`, `TestScreenRunsOnlyForBFARConsignments` |
| `1,5` read as 15 | A comma is accepted only as well-formed Indian or international grouping. Anything else is refused, quoting what was typed. Weight is kept in whole grams | `TestParseKg` |

## The named rules it implements

| Rule | What the tool does with it | Source (read on) |
|---|---|---|
| EIC Executive Instructions, Fish & Fishery Products, Issue 4 (March 2012), cl. 3 and 5.1: approval normally two years; renewal applied for at least 60 days before expiry | Default renewal warning of 60 days (editable). No expiry is calculated: the date on your approval is the one used. *Check current rules* | https://www.eicindia.gov.in/WebApp1/resources/PDF/Exec_Inst_F-n-FP.pdf (2026-12-29) |
| Same, cl. 15.2.1.2 (ii): certificate only for products from an establishment with a valid approval number | The approval must be valid on the shipment date | same |
| Same, cl. 15.2.1.1 (1): an EU health certificate is issued before or on the day of shipment, not retrospectively | A certificate dated after the shipment date is flagged | same |
| Same, cl. 15.2.1.2 (iii)-(iv): consignment-wise test reports from EIA or EIC-approved labs, quoting the invoice/PO number. For the EU, antibiotic residues for crustaceans and aquaculture products, cadmium for cephalopods | Report reference matched to the invoice; lab acceptance asked. Three starter requirements, loaded on request and unconfirmed | same |
| Same, cl. 15.2.1.2 (i): documents to go with the application | Documents checklist on Indian applications | same |
| BFAR FAO 210 (2001): product tests required by the importing country, at BFAR or accredited labs, as the basis of the health certificate | Lab acceptance asked; documents checklist on Philippine applications | https://www.bfar.da.gov.ph/wp-content/uploads/2021/06/Summary-of-Export-Regulations.pdf (2026-12-29) |
| BFAR FAO 228 (2008): products for the EU dispatched only from approved establishments with an official health certificate | Approval checks for PH consignments | same |
| RA 8550 as amended by RA 10654: coral banned except for research; CITES Appendix I trade banned | Hard stop in the species screen | https://lawphil.net/statutes/repacts/ra2015/ra_10654_2015.html (2026-12-22, project law check) |
| FAO 158 (triton/Charonia and Cassis), FAO 168 (wild *Tridacna gigas*, *T. derasa*, *Hippopus porcellanus*), FAO 168-2 (*Tridacna crocea* export suspended) | Hard stop | BFAR summary above |
| FAO 157: capiz (*Placuna placenta*) not gathered below 80 mm. FAO 11 (1935): gold-lip MOP 19 cm outside / 14 cm inside, black-lip MOP 11 / 9 cm, *Trochus maximus* 7.5 cm, *T. noduliferus* 5 cm, *Turbo marmoratus* 9 cm | Size asked and compared, minimum inclusive. Meeting it still needs BFAR's clearance | BFAR summary above |
| BFAR online export commodity clearance, launched 4 December 2026 | Pointed to; its reference is recorded on PH consignments | https://www.gmanetwork.com/news/money/economy/1012133/bfar-launches-digital-export-clearance-system/story/ (2026-12-22) |
| Application lead of 2 days | **This tool's own planning convention, not a rule.** Set your office's figure | none |

Not built in, on purpose:
- **No fee.** The EIC fee figures found disagreed. BFAR's 2021 summary mentions a 2001 certification fee, but it is too old to print.
- **No FDA Philippines rule.** None could be confirmed. Record what FDA tells you as a requirement.
- **No EU test list.** The EU's current rules are not shipped. The *Trochus niloticus* minimum is printed as "80cm" in BFAR's summary, which cannot be right, so the tool ships no figure for it.

## Install and run

```sh
go build .
./export-health-certificate-inspection -addr 127.0.0.1:8080 -data ./export-health-certificate-inspection-data.json
```

Open http://127.0.0.1:8080. Go 1.25+, standard library only. Run the tests with `go test ./...`.

**Your data:** one JSON file at the `-data` path, written atomically with mode 0600. Your own user account on this machine (and an administrator) can read it, and nobody else. It holds approval numbers, invoice numbers, consignees and certificate numbers. Nothing is sent anywhere, there is no telemetry, and exported filenames carry only the tool's internal id. A data file that is empty, cut off, or not this tool's is refused rather than opened as empty.

## Scope and accuracy: what it does NOT do

- It files nothing, issues nothing, and is connected to no EIC, BFAR, FDA or customs system.
- The application summary is **this tool's own working layout**. It is not the EIA Annexure 57 / 57-A form, a BFAR or FDA form, or a certificate. Copy it onto the current official form, checked against that form.
- It knows only what you record. **Ready** means nothing you recorded stops the application. It never means the consignment complies, or that a certificate will be issued.
- The Indian rules come from a 2012 document whose EU references have since been replaced. The Philippine shell orders come from a 2021 summary, so later changes may be missing. Both are marked *check current rules*.
- It does not know destination import conditions, residue limits or EU model-certificate wording; you record them.
- It works on one machine. There is no sync between devices.

MIT licensed.
