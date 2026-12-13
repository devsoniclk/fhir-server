// Copyright (c) 2026, WSO2 LLC. (https://www.wso2.com).
//
// WSO2 LLC. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

package store

import (
	"errors"
	"testing"

	"github.com/wso2/fhir-server/internal/searchparam"
)

func paramRegistry() *searchparam.Registry {
	reg := searchparam.NewRegistry()
	reg.Upsert(searchparam.Definition{
		ResourceType: "DiagnosticReport", ParamName: "status", ParamType: "token",
		FHIRPath: "DiagnosticReport.status",
	})
	reg.Upsert(searchparam.Definition{
		ResourceType: "DiagnosticReport", ParamName: "subject", ParamType: "reference",
		FHIRPath: "DiagnosticReport.subject", Targets: []string{"Patient", "Group"},
	})
	reg.Upsert(searchparam.Definition{
		ResourceType: "DiagnosticReport", ParamName: "date", ParamType: "date",
		FHIRPath: "DiagnosticReport.effective",
	})
	return reg
}

// An unknown parameter is an error under Prefer: handling=strict (FHIR R4
// 3.1.1.3) rather than a search that matches nothing.
func TestUnknownSearchParamStrict(t *testing.T) {
	b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry(), strict: true}
	b.applyParam("bogus-param", "1")

	var unsupported *UnsupportedParamError
	if !errors.As(b.err, &unsupported) {
		t.Fatalf("strict unknown param: err = %v, want UnsupportedParamError", b.err)
	}
}

// Under the default lenient handling the parameter is dropped, so it cannot
// narrow the result set, and it is reported back for the self link.
func TestUnknownSearchParamLenientIsIgnored(t *testing.T) {
	b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry()}
	b.applyParam("bogus-param", "1")

	if b.err != nil {
		t.Fatalf("lenient unknown param: unexpected error %v", b.err)
	}
	if b.predicateCount != 0 || b.where.Len() != 0 {
		t.Errorf("lenient unknown param added a predicate: where=%q count=%d", b.where.String(), b.predicateCount)
	}
	if len(b.ignored) != 1 || b.ignored[0] != "bogus-param" {
		t.Errorf("ignored = %v, want [bogus-param]", b.ignored)
	}
}

// An unsupported modifier is always an error, lenient or not (FHIR R4 3.1.1.4.4).
func TestUnknownModifierRejected(t *testing.T) {
	for _, strict := range []bool{false, true} {
		b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry(), strict: strict}
		b.applyParam("status:bogus", "final")

		var unsupported *UnsupportedParamError
		if !errors.As(b.err, &unsupported) {
			t.Errorf("strict=%v: status:bogus err = %v, want UnsupportedParamError", strict, b.err)
		}
	}
}

// A type modifier on a reference parameter is supported and must not be
// mistaken for an unknown modifier.
func TestReferenceTypeModifierStillAccepted(t *testing.T) {
	b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry()}
	b.applyParam("subject:Patient", "1")

	if b.err != nil {
		t.Fatalf("subject:Patient rejected: %v", b.err)
	}
	if b.predicateCount == 0 {
		t.Error("subject:Patient added no predicate")
	}
}

// A universal parameter is known on every resource type.
func TestUniversalParamAccepted(t *testing.T) {
	b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry(), strict: true}
	b.applyParam("_id", "abc")

	if b.err != nil {
		t.Fatalf("_id rejected: %v", b.err)
	}
}

// A modifier that is not defined for the parameter's own type is rejected, lenient
// or strict: FHIR R4 3.1.1.4.4 makes it a SHALL ("a modifier that the server does
// not support for that parameter"), and its own example is :text on a date.
// Checking the modifier against a global list let all of these through as plain
// equality, which answered a query the client never sent.
func TestModifierNotSupportedForParamType(t *testing.T) {
	cases := []struct{ key, value, why string }{
		{"status:contains", "final", ":contains is a string modifier"},
		{"status:Patient", "1", "a type modifier needs a reference parameter"},
		{"date:text", "2020", ":text is not defined for a date parameter"},
		{"subject:above", "x", ":above is not defined for a reference parameter"},
	}
	for _, strict := range []bool{false, true} {
		for _, tc := range cases {
			b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry(), strict: strict}
			b.applyParam(tc.key, tc.value)
			var unsupported *UnsupportedParamError
			if !errors.As(b.err, &unsupported) {
				t.Errorf("strict=%v %s (%s): err = %v, want UnsupportedParamError", strict, tc.key, tc.why, b.err)
			}
		}
	}
}

// The modifiers the spec does define for each type must keep working.
func TestModifierSupportedForParamType(t *testing.T) {
	// :in, :not-in, :above and :below on a token need a terminology server, so they
	// are rejected when FHIR_TERMINOLOGY_URL is unset rather than being unsupported.
	for _, key := range []string{"status:text", "status:not", "status:of-type", "subject:identifier", "subject:Patient", "date:missing"} {
		b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry(), strict: true}
		b.applyParam(key, "final")
		var unsupported *UnsupportedParamError
		if errors.As(b.err, &unsupported) {
			t.Errorf("%s rejected: %v", key, b.err)
		}
	}
}

// The ignored list carries the raw query key, modifiers included, because the self
// link is keyed by the key as the client sent it. Recording the bare name left
// "?bogus-param:missing=false" in the self link.
func TestIgnoredRecordsRawKey(t *testing.T) {
	b := &queryBuilder{rt: "DiagnosticReport", reg: paramRegistry()}
	b.applyParam("bogus-param:missing", "false")
	if len(b.ignored) != 1 || b.ignored[0] != "bogus-param:missing" {
		t.Errorf("ignored = %v, want [bogus-param:missing]", b.ignored)
	}
}
