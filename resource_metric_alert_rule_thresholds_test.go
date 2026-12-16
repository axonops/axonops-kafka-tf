package main

import (
	"testing"

	axonopsClient "terraform-provider-axonops/client"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestThresholdFlagsFromAPI(t *testing.T) {
	tests := []struct {
		name                      string
		rule                      axonopsClient.MetricAlertRule
		wantWarning, wantCritical bool
	}{
		{"stored without flags", axonopsClient.MetricAlertRule{WarningValue: 70, CriticalValue: 90}, true, true},
		{"stored without flags, equal values", axonopsClient.MetricAlertRule{WarningValue: 90, CriticalValue: 90}, false, true},
		{"critical only", axonopsClient.MetricAlertRule{WarningValue: 70, CriticalValue: 90, CriticalValueActive: true}, false, true},
		{"warning only", axonopsClient.MetricAlertRule{WarningValue: 70, CriticalValue: 90, WarningValueActive: true}, true, false},
		{"both", axonopsClient.MetricAlertRule{WarningValue: 70, CriticalValue: 90, WarningValueActive: true, CriticalValueActive: true}, true, true},
		{"warning flag set, equal values", axonopsClient.MetricAlertRule{WarningValue: 90, CriticalValue: 90, WarningValueActive: true, CriticalValueActive: true}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, c := thresholdFlagsFromAPI(&tt.rule)
			if w != tt.wantWarning || c != tt.wantCritical {
				t.Errorf("got warning=%v critical=%v, want %v %v", w, c, tt.wantWarning, tt.wantCritical)
			}
		})
	}
}

func TestResolveThresholdFlags(t *testing.T) {
	tests := []struct {
		name                      string
		warningValue, critical    float64
		warning, criticalEnabled  types.Bool
		wantWarning, wantCritical bool
	}{
		{"unset", 70, 90, types.BoolNull(), types.BoolUnknown(), true, true},
		{"unset, equal values", 90, 90, types.BoolUnknown(), types.BoolNull(), false, true},
		{"explicit kept", 70, 90, types.BoolValue(false), types.BoolValue(true), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := metricAlertRuleResourceData{
				WarningValue:    types.Float64Value(tt.warningValue),
				CriticalValue:   types.Float64Value(tt.critical),
				WarningEnabled:  tt.warning,
				CriticalEnabled: tt.criticalEnabled,
			}
			resolveThresholdFlags(&d)
			if d.WarningEnabled.ValueBool() != tt.wantWarning || d.CriticalEnabled.ValueBool() != tt.wantCritical {
				t.Errorf("got warning=%v critical=%v, want %v %v",
					d.WarningEnabled.ValueBool(), d.CriticalEnabled.ValueBool(), tt.wantWarning, tt.wantCritical)
			}
		})
	}
}

func TestEffectiveSegmentTimeout(t *testing.T) {
	for in, want := range map[string]string{"": "2h", "0s": "2h", "0m": "2h", "2h": "2h", "90m": "90m"} {
		if got := effectiveSegmentTimeout(in); got != want {
			t.Errorf("effectiveSegmentTimeout(%q) = %q, want %q", in, got, want)
		}
	}
}
