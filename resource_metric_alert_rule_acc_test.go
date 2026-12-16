package main

import (
	"fmt"
	"regexp"
	"testing"

	axonopsClient "terraform-provider-axonops/client"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// seedMetricDashboard populates the mock server with a dashboard/panel pair
// that resource_metric_alert_rule.go's dashboard-resolution logic can find,
// mirroring the shape of client.DashboardTemplateResponse.
func seedMetricDashboardFixture(srv *mockAxonOpsServer, clusterType, clusterName string) {
	srv.seedDashboard(clusterType, clusterName, axonopsClient.Dashboard{
		UUID: "dash-uuid-1",
		Name: "Overview",
		Panels: []axonopsClient.DashboardPanel{
			{
				UUID:  "panel-uuid-1",
				Title: "CPU Usage",
				Type:  "timeseries",
				Details: axonopsClient.DashboardPanelDetails{
					Queries: []axonopsClient.DashboardPanelQuery{
						{Query: `cpu_usage{dc=~'$dc'}`},
					},
				},
			},
		},
	})
}

func TestAccMetricAlertRule_createAndRead(t *testing.T) {
	srv := newAccTestServer(t)
	seedMetricDashboardFixture(srv, "cassandra", "ccluster")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name   = "ccluster"
  cluster_type   = "cassandra"
  name           = "cpu-high"
  operator       = ">"
  warning_value  = 70
  critical_value = 90
  duration       = "5m"
  dashboard      = "Overview"
  chart          = "CPU Usage"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("axonops_metric_alert_rule.m", "id"),
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "correlation_id", "panel-uuid-1"),
				),
			},
		},
	})
}

func TestAccMetricAlertRule_unresolvableDashboardFailsAtApply(t *testing.T) {
	srv := newAccTestServer(t)
	// No dashboard fixture seeded.

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name   = "ccluster"
  cluster_type   = "cassandra"
  name           = "cpu-high"
  operator       = ">"
  warning_value  = 70
  critical_value = 90
  duration       = "5m"
  dashboard      = "Nonexistent"
  chart          = "Missing Chart"
}
`,
				ExpectError: regexp.MustCompile(`dashboard "Nonexistent" not found`),
			},
		},
	})
}

// TestAccMetricAlertRule_importFailsWhenChartUnresolvable verifies that
// importing an alert rule whose correlation_id does not match any panel UUID
// in the cluster's dashboard templates fails the import with a clear error,
// since dashboard/chart are Required attributes the import cannot leave
// unset.
func TestAccMetricAlertRule_importFailsWhenChartUnresolvable(t *testing.T) {
	srv := newAccTestServer(t)
	seedMetricDashboardFixture(srv, "cassandra", "ccluster")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name   = "ccluster"
  cluster_type   = "cassandra"
  name           = "cpu-high"
  operator       = ">"
  warning_value  = 70
  critical_value = 90
  duration       = "5m"
  dashboard      = "Overview"
  chart          = "CPU Usage"
}
`,
			},
			{
				PreConfig: func() {
					// Simulate the dashboard/panel being renamed or removed
					// out-of-band: the alert rule's stored correlationId no
					// longer resolves to any panel.
					srv.mu.Lock()
					srv.dashboards[clusterKey("cassandra", "ccluster")] = &axonopsClient.DashboardTemplateResponse{}
					srv.mu.Unlock()
				},
				ResourceName:      "axonops_metric_alert_rule.m",
				ImportState:       true,
				ImportStateVerify: false,
				ImportStateIdFunc: testAccAlertRuleImportStateID("axonops_metric_alert_rule.m"),
				ExpectError:       regexp.MustCompile(`Could not resolve dashboard/chart names from correlation ID`),
			},
		},
	})
}

// TestAccMetricAlertRule_escapedDollarChartNoDrift covers a chart title with a
// literal "$" configured as "$$": the post-apply plan must keep the
// configured spelling instead of showing a diff to the API's "$" title.
func TestAccMetricAlertRule_escapedDollarChartNoDrift(t *testing.T) {
	srv := newAccTestServer(t)
	srv.seedDashboard("cassandra", "ccluster", axonopsClient.Dashboard{
		UUID: "dash-uuid-1",
		Name: "Overview",
		Panels: []axonopsClient.DashboardPanel{{
			UUID:  "panel-uuid-1",
			Title: "Max Size per $groupBy",
			Type:  "timeseries",
			Details: axonopsClient.DashboardPanelDetails{
				Queries: []axonopsClient.DashboardPanelQuery{{Query: `max(cas_size) by ($groupBy)`}},
			},
		}},
	})
	config := testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name   = "ccluster"
  cluster_type   = "cassandra"
  name           = "size-high"
  operator       = ">"
  warning_value  = 70
  critical_value = 90
  duration       = "5m"
  dashboard      = "Overview"
  chart          = "Max Size per $$groupBy"
  metric         = "max(cas_size) by (keyspace)"
}
`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "chart", "Max Size per $$groupBy"),
			},
			{Config: config, PlanOnly: true},
		},
	})
}

// TestAccMetricAlertRule_thresholdFlags covers warning_enabled/critical_enabled:
// unset they default to both on, a critical-only rule is sent to the server
// with only criticalValueActive set, and it imports with the same flags.
func TestAccMetricAlertRule_thresholdFlags(t *testing.T) {
	srv := newAccTestServer(t)
	seedMetricDashboardFixture(srv, "cassandra", "ccluster")

	storedFlags := func(warning, critical bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			srv.mu.Lock()
			defer srv.mu.Unlock()
			for _, rules := range srv.alertRules {
				for _, r := range rules {
					if r.Alert == "cpu-high" {
						if r.WarningValueActive != warning || r.CriticalValueActive != critical {
							return fmt.Errorf("stored flags warning=%v critical=%v, want %v %v",
								r.WarningValueActive, r.CriticalValueActive, warning, critical)
						}
						return nil
					}
				}
			}
			return fmt.Errorf("alert rule cpu-high not stored")
		}
	}

	config := func(flags string) string {
		return testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name   = "ccluster"
  cluster_type   = "cassandra"
  name           = "cpu-high"
  operator       = ">"
  warning_value  = 70
  critical_value = 90
  duration       = "5m"
  dashboard      = "Overview"
  chart          = "CPU Usage"
` + flags + `
}
`
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "warning_enabled", "true"),
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "critical_enabled", "true"),
					storedFlags(true, true),
				),
			},
			{
				Config: config(`  warning_enabled = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "warning_enabled", "false"),
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "critical_enabled", "true"),
					storedFlags(false, true),
				),
			},
			{
				ResourceName:      "axonops_metric_alert_rule.m",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return "cassandra/ccluster/" + s.RootModule().Resources["axonops_metric_alert_rule.m"].Primary.ID, nil
				},
			},
		},
	})
}

func TestAccMetricAlertRule_bothThresholdsDisabledRejected(t *testing.T) {
	srv := newAccTestServer(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name     = "ccluster"
  cluster_type     = "cassandra"
  name             = "cpu-high"
  operator         = ">"
  warning_value    = 70
  critical_value   = 90
  duration         = "5m"
  dashboard        = "Overview"
  chart            = "CPU Usage"
  warning_enabled  = false
  critical_enabled = false
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`At least one threshold must be evaluated`),
			},
		},
	})
}

// TestAccMetricAlertRule_warningDefaultFollowsValues guards against an unset
// warning_enabled keeping its value from state: a rule created with equal
// thresholds (warning off) must turn the warning threshold on once the
// values differ, and must send that to the server.
func TestAccMetricAlertRule_warningDefaultFollowsValues(t *testing.T) {
	srv := newAccTestServer(t)
	seedMetricDashboardFixture(srv, "cassandra", "ccluster")

	storedWarning := func(want bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			srv.mu.Lock()
			defer srv.mu.Unlock()
			for _, rules := range srv.alertRules {
				for _, r := range rules {
					if r.Alert == "lag" {
						if r.WarningValueActive != want {
							return fmt.Errorf("stored warningValueActive=%v, want %v", r.WarningValueActive, want)
						}
						return nil
					}
				}
			}
			return fmt.Errorf("alert rule lag not stored")
		}
	}

	config := func(critical int) string {
		return testAccProviderConfig(srv.URL()) + fmt.Sprintf(`
resource "axonops_metric_alert_rule" "m" {
  cluster_name   = "ccluster"
  cluster_type   = "cassandra"
  name           = "lag"
  operator       = ">"
  warning_value  = 1
  critical_value = %d
  duration       = "5m"
  dashboard      = "Overview"
  chart          = "CPU Usage"
}
`, critical)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "warning_enabled", "false"),
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "critical_enabled", "true"),
				),
			},
			{
				Config: config(5),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_metric_alert_rule.m", "warning_enabled", "true"),
					storedWarning(true),
				),
			},
		},
	})
}

func TestAccMetricAlertRule_warningEnabledWithEqualValuesRejected(t *testing.T) {
	srv := newAccTestServer(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_metric_alert_rule" "m" {
  cluster_name    = "ccluster"
  cluster_type    = "cassandra"
  name            = "cpu-high"
  operator        = ">"
  warning_value   = 90
  critical_value  = 90
  duration        = "5m"
  dashboard       = "Overview"
  chart           = "CPU Usage"
  warning_enabled = true
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`warning_enabled cannot be true when warning_value equals critical_value`),
			},
		},
	})
}
