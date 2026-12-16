package main

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccCassandraAdaptiveRepair_createUpdateImport(t *testing.T) {
	srv := newAccTestServer(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_cassandra_adaptive_repair" "a" {
  cluster_name = "ccluster"
  cluster_type = "cassandra"
  active       = true
}
`,
				Check: resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "active", "true"),
			},
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_cassandra_adaptive_repair" "a" {
  cluster_name = "ccluster"
  cluster_type = "cassandra"
  active       = false
}
`,
				Check: resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "active", "false"),
			},
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_cassandra_adaptive_repair" "a" {
  cluster_name              = "ccluster"
  cluster_type              = "cassandra"
  active                    = true
  max_concurrent_segments   = 20
  repair_ahead_of_schedule  = true
  segment_target_size_mb    = 2048
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "max_concurrent_segments", "20"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "repair_ahead_of_schedule", "true"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "segment_target_size_mb", "2048"),
				),
			},
			{
				ResourceName:                         "axonops_cassandra_adaptive_repair.a",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "cluster_name",
				ImportStateId:                        "cassandra/ccluster",
			},
		},
	})
}

// TestAccCassandraAdaptiveRepair_segmentAndPaxosSettings covers the segment
// timeout, per-table segment limit and Paxos options, including import.
func TestAccCassandraAdaptiveRepair_segmentAndPaxosSettings(t *testing.T) {
	srv := newAccTestServer(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_cassandra_adaptive_repair" "a" {
  cluster_name = "ccluster"
  cluster_type = "cassandra"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "segment_timeout", "2h"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "max_segments_per_table", "131072"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "skip_paxos", "false"),
				),
			},
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_cassandra_adaptive_repair" "a" {
  cluster_name           = "ccluster"
  cluster_type           = "cassandra"
  segment_timeout        = "90m"
  max_segments_per_table = 4096
  skip_paxos             = true
  optimise_streams       = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "segment_timeout", "90m"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "max_segments_per_table", "4096"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "skip_paxos", "true"),
					resource.TestCheckResourceAttr("axonops_cassandra_adaptive_repair.a", "optimise_streams", "true"),
				),
			},
			{
				ResourceName:                         "axonops_cassandra_adaptive_repair.a",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "cluster_name",
				ImportStateId:                        "cassandra/ccluster",
			},
		},
	})
}

func TestAccCassandraAdaptiveRepair_conflictingPaxosRejected(t *testing.T) {
	srv := newAccTestServer(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProviderConfig(srv.URL()) + `
resource "axonops_cassandra_adaptive_repair" "a" {
  cluster_name = "ccluster"
  skip_paxos   = true
  paxos_only   = true
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`skip_paxos and paxos_only cannot both be true`),
			},
		},
	})
}
