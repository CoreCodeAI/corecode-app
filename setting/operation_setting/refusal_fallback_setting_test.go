package operation_setting

import "testing"

func defaultRefusalFallback() RefusalFallbackSetting {
	return refusalFallbackSetting
}

func TestRefusalFallbackCategories(t *testing.T) {
	setting := defaultRefusalFallback()
	for _, category := range []string{"cyber", "cryptanalysis", "bio", "frontier_llm", "CYBER"} {
		if !setting.FallbackCategory(category) {
			t.Fatalf("category %q should be answered by a fallback", category)
		}
	}
	// An uncategorized refusal is Anthropic's "null" category, which it also
	// routes to a fallback model.
	if !setting.FallbackCategory("") {
		t.Fatal("an uncategorized refusal should be answered by a fallback")
	}
	// Anthropic recommends no fallback model for these two, so a fallback
	// would spend a second pool refusal for nothing.
	for _, category := range []string{"reasoning_extraction", "general_harms"} {
		if setting.FallbackCategory(category) {
			t.Fatalf("category %q has no fallback model and must not be answered by one", category)
		}
	}
}

func TestRefusalFallbackNextModel(t *testing.T) {
	setting := defaultRefusalFallback()
	cases := []struct {
		name      string
		requested string
		servedBy  string
		category  string
		want      string
	}{
		// bio starts at the closest permitted target.
		{"bio takes the first of the chain", "claude-opus-5-5", "claude-opus-5-5", "bio", "claude-opus-5"},
		{"bio on 5.6 takes 5.5", "claude-opus-5-6", "claude-opus-5-6", "bio", "claude-opus-5-5"},
		{"bio on sonnet 5.5", "claude-sonnet-5-5", "claude-sonnet-5-5", "bio", "claude-sonnet-5"},
		// cyber skips the models that refuse it too, as Anthropic's own
		// routing does: Opus 5.5 goes straight to Opus 4.8.
		{"cyber takes the last of the chain", "claude-opus-5-5", "claude-opus-5-5", "cyber", "claude-opus-4-8"},
		{"cryptanalysis takes the last of the chain", "claude-opus-5-6", "claude-opus-5-6", "cryptanalysis", "claude-opus-4-8"},
		// A fallback model refused in turn walks one further down.
		{"a refused fallback walks on", "claude-opus-5-6", "claude-opus-5-5", "bio", "claude-opus-5"},
		{"the end of the chain stops", "claude-opus-5-5", "claude-opus-4-8", "bio", ""},
		{"a fallback refusing cyber skips to the last", "claude-opus-5-6", "claude-opus-5-5", "cyber", "claude-opus-4-8"},
		{"the last model refusing cyber stops", "claude-opus-5-5", "claude-opus-4-8", "cyber", ""},
		{"an uncategorized refusal falls back", "claude-opus-5-5", "claude-opus-5-5", "", "claude-opus-5"},
		// Categories and models without a fallback.
		{"reasoning_extraction has no fallback", "claude-opus-5-5", "claude-opus-5-5", "reasoning_extraction", ""},
		{"general_harms has no fallback", "claude-opus-5-5", "claude-opus-5-5", "general_harms", ""},
		{"haiku has no chain", "claude-haiku-5-5", "claude-haiku-5-5", "bio", ""},
		{"an unknown model has no chain", "gpt-5", "gpt-5", "bio", ""},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := setting.NextModel(test.requested, test.servedBy, test.category); got != test.want {
				t.Fatalf("NextModel(%q, %q, %q) = %q, want %q", test.requested, test.servedBy, test.category, got, test.want)
			}
		})
	}
}

// Every chained target must be one Anthropic permits for the requested model,
// or the fallback attempt asks for a model the upstream refuses to route.
func TestRefusalFallbackChainsArePermittedTargets(t *testing.T) {
	permitted := map[string][]string{
		"claude-opus-5-6":   {"claude-opus-5-5", "claude-opus-5", "claude-opus-4-8"},
		"claude-opus-5-5":   {"claude-opus-5", "claude-opus-4-8"},
		"claude-opus-5":     {"claude-opus-4-8"},
		"claude-sonnet-5-6": {"claude-sonnet-5-5", "claude-sonnet-5"},
		"claude-sonnet-5-5": {"claude-sonnet-5"},
		"claude-fable-5-2":  {"claude-fable-5-1", "claude-opus-5", "claude-opus-4-8"},
		"claude-fable-5-1":  {"claude-opus-5", "claude-opus-4-8"},
	}
	setting := defaultRefusalFallback()
	for requested, want := range permitted {
		chain := setting.Chain(requested)
		if len(chain) != len(want) {
			t.Fatalf("chain of %s is %v, want %v", requested, chain, want)
		}
		for i := range want {
			if chain[i] != want[i] {
				t.Fatalf("chain of %s is %v, want %v", requested, chain, want)
			}
		}
	}
}

func TestValidateRefusalFallbackOption(t *testing.T) {
	if err := ValidateRefusalFallbackOption("sticky_seconds", "-1"); err == nil {
		t.Fatal("a negative sticky period should be rejected")
	}
	if err := ValidateRefusalFallbackOption("sticky_seconds", "0"); err != nil {
		t.Fatalf("0 turns stickiness off and should be accepted: %s", err)
	}
	if err := ValidateRefusalFallbackOption("chains", "claude-opus-5-5"); err == nil {
		t.Fatal("a chain line without a target should be rejected")
	}
	if err := ValidateRefusalFallbackOption("chains", "claude-opus-5-5>claude-opus-5\n\n"); err != nil {
		t.Fatalf("a valid chain should be accepted: %s", err)
	}
}

// A chain that names a model twice, or the requested model itself, must still
// end: the relay follows it until it runs out.
func TestRefusalFallbackChainAlwaysEnds(t *testing.T) {
	setting := defaultRefusalFallback()
	setting.Chains = "model-a>model-b>model-a>model-b>MODEL-B>model-c"
	for _, category := range []string{"bio", "cyber"} {
		servedBy, steps := "model-a", 0
		for {
			next := setting.NextModel("model-a", servedBy, category)
			if next == "" {
				break
			}
			if steps++; steps > 2 {
				t.Fatalf("the %s chain does not end: reached %s after %s", category, next, servedBy)
			}
			servedBy = next
		}
		if servedBy != "model-c" {
			t.Fatalf("the %s chain ended at %s, want model-c", category, servedBy)
		}
	}
	for _, value := range []string{"model-a>model-a", "model-a>model-b>Model-B", "model-a>model-b>", ">model-b"} {
		if err := ValidateRefusalFallbackOption("chains", value); err == nil {
			t.Fatalf("chain %q should be rejected", value)
		}
	}
}
