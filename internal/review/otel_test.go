package review

import (
	"reflect"
	"testing"
)

func TestOTelSetupArgs(t *testing.T) {
	s := &OTelSetup{Endpoint: "http://127.0.0.1:4318", ChainPart: "plan_review", ReviewID: "attempt-3:1", Issue: 824}
	want := []string{
		"-c", `otel.exporter={otlp-http={endpoint="http://127.0.0.1:4318/v1/logs",protocol="binary"}}`,
		"-c", `otel.trace_exporter="none"`,
		"-c", `otel.metrics_exporter="none"`,
		"-c", `otel.span_attributes={"lighthouse.chain_part"="plan_review","lighthouse.issue"="824","lighthouse.review_id"="attempt-3:1"}`,
	}
	if got := s.Args(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Args() = %q\nwant %q", got, want)
	}
}

func TestOTelSetupArgsNil(t *testing.T) {
	var s *OTelSetup
	if got := s.Args(); got != nil {
		t.Fatalf("nil Args() = %q, want nil", got)
	}
}

func TestOTelSetupArgsIssueZero(t *testing.T) {
	s := &OTelSetup{Endpoint: "http://x", ChainPart: "p", ReviewID: "r"}
	got := s.Args()
	if last := got[len(got)-1]; last != `otel.span_attributes={"lighthouse.chain_part"="p","lighthouse.review_id"="r"}` {
		t.Fatalf("span attributes = %q", last)
	}
}

func TestOTelSetupEnv(t *testing.T) {
	full := &OTelSetup{ChainPart: "plan_review", ReviewID: "attempt-3:1", Issue: 824, Repo: "acme/x"}
	cases := []struct {
		name string
		s    *OTelSetup
		base []string
		want []string
	}{
		{"nil", nil, []string{"A=1"}, []string{"A=1"}},
		{"user value first, in place",
			&OTelSetup{ChainPart: "plan_review", ReviewID: "attempt-3:1", Issue: 824},
			[]string{"A=1", "OTEL_RESOURCE_ATTRIBUTES=team=x", "B=2"},
			[]string{"A=1", "OTEL_RESOURCE_ATTRIBUTES=team=x,lighthouse.chain_part=plan_review,lighthouse.issue=824,lighthouse.review_id=attempt-3:1", "B=2"}},
		{"no existing value: appended, no leading comma",
			&OTelSetup{ChainPart: "plan_review", ReviewID: "r", Issue: 824},
			[]string{"A=1"},
			[]string{"A=1", "OTEL_RESOURCE_ATTRIBUTES=lighthouse.chain_part=plan_review,lighthouse.issue=824,lighthouse.review_id=r"}},
		{"issue zero omitted",
			&OTelSetup{ChainPart: "p", ReviewID: "r"},
			nil,
			[]string{"OTEL_RESOURCE_ATTRIBUTES=lighthouse.chain_part=p,lighthouse.review_id=r"}},
		{"repo first",
			full,
			[]string{"OTEL_RESOURCE_ATTRIBUTES=team=x"},
			[]string{"OTEL_RESOURCE_ATTRIBUTES=team=x,lighthouse.repo=acme/x,lighthouse.chain_part=plan_review,lighthouse.issue=824,lighthouse.review_id=attempt-3:1"}},
		{"user repo stays",
			full,
			[]string{"OTEL_RESOURCE_ATTRIBUTES=lighthouse.repo=mine,team=x,"},
			[]string{"OTEL_RESOURCE_ATTRIBUTES=lighthouse.repo=mine,team=x,lighthouse.chain_part=plan_review,lighthouse.issue=824,lighthouse.review_id=attempt-3:1"}},
		{"inherited review labels do not win",
			full,
			[]string{"OTEL_RESOURCE_ATTRIBUTES=lighthouse.chain_part=lane,team=x, lighthouse.issue =7,lighthouse.review_id=old"},
			[]string{"OTEL_RESOURCE_ATTRIBUTES=team=x,lighthouse.repo=acme/x,lighthouse.chain_part=plan_review,lighthouse.issue=824,lighthouse.review_id=attempt-3:1"}},
		{"inherited issue stays when the review has none",
			&OTelSetup{ChainPart: "p", ReviewID: "r"},
			[]string{"OTEL_RESOURCE_ATTRIBUTES=lighthouse.issue=7"},
			[]string{"OTEL_RESOURCE_ATTRIBUTES=lighthouse.issue=7,lighthouse.chain_part=p,lighthouse.review_id=r"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := append([]string(nil), c.base...)
			got := c.s.Env(base)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Env() = %q\nwant %q", got, c.want)
			}
			if !reflect.DeepEqual(base, c.base) && (len(base) != 0 || len(c.base) != 0) {
				t.Fatalf("base mutated: %q", base)
			}
		})
	}
}
