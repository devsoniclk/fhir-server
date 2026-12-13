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
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package fhirpath

import "testing"

// A numeric literal on either side of a comparison has to be read as a number.
// Without it the comparison falls back to string comparison, and comparing
// against the empty string makes ">" true and "<" false for every value, so an
// invariant such as value.ofType(Quantity).value > 0 passes on a negative value.
func TestEvaluateBoolNumericComparison(t *testing.T) {
	negative := map[string]any{"resourceType": "Observation", "status": "final",
		"valueQuantity": map[string]any{"value": -1.0}}
	positive := map[string]any{"resourceType": "Observation", "status": "final",
		"valueQuantity": map[string]any{"value": 1.5}}

	cases := []struct {
		expr string
		res  map[string]any
		want bool
	}{
		{"valueQuantity.value > 0", negative, false},
		{"valueQuantity.value < 0", negative, true},
		{"valueQuantity.value >= 0", negative, false},
		{"valueQuantity.value <= 0", negative, true},
		{"valueQuantity.value = -1", negative, true},
		{"valueQuantity.value != -1", negative, false},
		{"valueQuantity.value > 0", positive, true},
		{"valueQuantity.value < 0", positive, false},
		{"1 = 1", negative, true},
		{"1 < 2", negative, true},
		// A count() is a value as well; both operands used to read as "" and
		// compared equal, so a count comparison passed whatever the count was.
		{"valueQuantity.value.count() = 1", negative, true},
		{"valueQuantity.unit.count() = 0", negative, true},
		{"valueQuantity.unit.count() > 0", negative, false},
	}
	for _, c := range cases {
		got, err := EvaluateBool(c.expr, c.res)
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %v, want %v", c.expr, got, c.want)
		}
	}
}

// A comparison whose right-hand side is a quoted string has to split at the
// operator. The backward scan skipped a quoted string by jumping to its opening
// quote and continuing from there, so it walked past the operator and every
// "=" against a literal read as false, including 'a' = 'a'.
func TestEvaluateBoolStringComparison(t *testing.T) {
	r := map[string]any{"resourceType": "Observation", "status": "final"}
	cases := []struct {
		expr string
		want bool
	}{
		{"status = 'final'", true},
		{"status = 'preliminary'", false},
		{"status != 'final'", false},
		{"status != 'preliminary'", true},
		{"'a' = 'a'", true},
		{"'a' = 'b'", false},
		{"status = status", true},
	}
	for _, c := range cases {
		got, err := EvaluateBool(c.expr, r)
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %v, want %v", c.expr, got, c.want)
		}
	}
}
