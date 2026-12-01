package maintenance

import "testing"

func TestInputValidation(t *testing.T) {
	for _, input := range []Issue{{"bad", "warning"}, {"Valid report", "urgent"}, {"bad\x00report", "critical"}} {
		if input.Validate() == nil {
			t.Fatal("invalid issue accepted")
		}
	}
	valid := Issue{"  Motor vibration detected  ", "critical"}
	if valid.Validate() != nil || valid.Description != "Motor vibration detected" {
		t.Fatal("issue normalization failed")
	}
	for _, input := range []Service{{Summary: "bad"}, {Summary: "Valid service", ResolveIssueIDs: []string{"bad"}}, {Summary: "Valid service", ResolveIssueIDs: []string{"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000001"}}} {
		if input.Validate() == nil {
			t.Fatal("invalid service accepted")
		}
	}
}

func TestServiceCostValidation(t *testing.T) {
	currency := "EGP"
	invalid := "egp"
	cost := int64(1500)
	negative := int64(-1)
	for _, input := range []Service{{Summary: "Motor replaced", CostMinor: &cost}, {Summary: "Motor replaced", CostCurrency: &currency}, {Summary: "Motor replaced", CostMinor: &negative, CostCurrency: &currency}, {Summary: "Motor replaced", CostMinor: &cost, CostCurrency: &invalid}} {
		if input.Validate() == nil {
			t.Fatal("invalid cost accepted")
		}
	}
	valid := Service{Summary: "Motor replaced", CostMinor: &cost, CostCurrency: &currency}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
}
