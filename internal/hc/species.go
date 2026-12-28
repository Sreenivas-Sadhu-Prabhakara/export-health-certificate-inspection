package hc

import (
	"fmt"
	"strings"
	"unicode"
)

// Screen outcomes. There is deliberately no "allowed": a species the tool has
// no rule for, or one that meets a size minimum, still goes to BFAR.
const (
	ScreenBanned   = "banned"     // hard stop
	ScreenSize     = "size"       // a minimum size applies and is not met or not given
	ScreenSizeMet  = "size-met"   // meets the minimum in this tool's data; BFAR still decides
	ScreenAskBFAR  = "ask-bfar"   // not in this tool's data
	ScreenQuestion = "unanswered" // the coral or CITES question is not answered
)

// ScreenResult is the answer of the Philippine species screen.
type ScreenResult struct {
	Outcome string `json:"outcome"`
	Message string `json:"message"`
	Basis   string `json:"basis"`
	Source  Source `json:"source"`
	Blocks  bool   `json:"blocks"`
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
}

func startsWithWords(have, want []string) bool {
	if len(want) == 0 || len(have) < len(want) {
		return false
	}
	for i := range want {
		if have[i] != want[i] {
			return false
		}
	}
	return true
}

// MatchSpecies finds the rule for a typed scientific or common name.
func MatchSpecies(name string) (SpeciesRule, bool) {
	have := words(name)
	for _, rule := range SpeciesRules {
		for _, m := range rule.Match {
			if startsWithWords(have, words(m)) {
				return rule, true
			}
		}
	}
	return SpeciesRule{}, false
}

// ScreenSpecies runs the Philippine export screen the law check asks for:
// hard stop on coral, CITES Appendix I, triton, helmet shell and the named giant
// clams; ask for size where a minimum exists; "ask BFAR" for anything else.
func ScreenSpecies(species string, in ScreenInput) ScreenResult {
	law := "RA 8550 as amended by RA 10654"
	if in.Coral == "yes" {
		return ScreenResult{ScreenBanned, "Coral, raw or worked, may not be exported except for research (" + law + ").", law, SrcRA10654, true}
	}
	if in.CITESI == "yes" {
		return ScreenResult{ScreenBanned, "Trade in CITES Appendix I species is banned (" + law + ").", law, SrcRA10654, true}
	}
	if in.Coral == "" || in.CITESI == "" {
		return ScreenResult{ScreenQuestion, "Answer both questions - is any of it coral, and is the species on CITES Appendix I? - before this screen can say anything.", law, SrcRA10654, true}
	}
	if strings.TrimSpace(species) == "" {
		return ScreenResult{ScreenAskBFAR, "No species is recorded on the consignment, so the screen cannot look it up. Record the scientific name, and ask BFAR.", "", SrcBFAR, true}
	}
	rule, ok := MatchSpecies(species)
	if !ok {
		return ScreenResult{ScreenAskBFAR, fmt.Sprintf("%q is not in this tool's data. That is not a clearance: ask BFAR, through its online export clearance.", species), "", SrcECCAS, in.ClearanceRef == ""}
	}
	if rule.Banned {
		return ScreenResult{ScreenBanned, rule.Label + " may not be exported (" + rule.Basis + ", under " + law + ").", rule.Basis, rule.Source, true}
	}
	min, how := rule.MinMM, "outside"
	if in.SizeInside {
		min, how = rule.MinInMM, "inside"
		if min == 0 {
			return ScreenResult{ScreenSize, fmt.Sprintf("%s has no inside-measurement minimum in this tool's data. Measure it the way %s states.", rule.Label, rule.Basis), rule.Basis, rule.Source, true}
		}
	}
	if in.SizeMM == 0 {
		return ScreenResult{ScreenSize, fmt.Sprintf("%s has a minimum size (%s). Give the size of the smallest piece in the lot.", rule.Label, rule.Basis), rule.Basis, rule.Source, true}
	}
	if in.SizeMM < min {
		return ScreenResult{ScreenSize, fmt.Sprintf("The smallest piece, %d mm (%s), is below the %d mm minimum for %s (%s).", in.SizeMM, how, min, rule.Label, rule.Basis), rule.Basis, rule.Source, true}
	}
	return ScreenResult{ScreenSizeMet, fmt.Sprintf("%d mm (%s) meets the %d mm minimum for %s in this tool's data (%s, from BFAR's 2021 summary). BFAR's clearance still decides.", in.SizeMM, how, min, rule.Label, rule.Basis), rule.Basis, rule.Source, in.ClearanceRef == ""}
}
