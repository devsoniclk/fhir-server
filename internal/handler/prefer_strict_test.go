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

package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wso2/fhir-server/internal/store"
)

func TestPreferStrict(t *testing.T) {
	cases := map[string]bool{
		"":                                       false,
		"handling=lenient":                       false,
		"handling=strict":                        true,
		"Handling=Strict":                        true,
		"return=representation, handling=strict": true,
		"return=representation":                  false,
	}
	for header, want := range cases {
		r := httptest.NewRequest("GET", "/fhir/r4/DiagnosticReport", nil)
		if header != "" {
			r.Header.Set("Prefer", header)
		}
		if got := preferStrict(r); got != want {
			t.Errorf("Prefer=%q: preferStrict = %v, want %v", header, got, want)
		}
	}
}

// The self link is built from the request map, which is keyed by the query key as
// sent, so the ignored list has to carry that key rather than the bare name.
func TestDropIgnoredParamsUsesRawKey(t *testing.T) {
	params := map[string][]string{
		"bogus-param:missing": {"false"},
		"status":              {"final"},
	}
	dropIgnoredParams(params, []string{"bogus-param:missing"})
	if _, ok := params["bogus-param:missing"]; ok {
		t.Error("ignored parameter is still in the self link")
	}
	if _, ok := params["status"]; !ok {
		t.Error("a used parameter was dropped from the self link")
	}
}

// A rejected modifier or unknown parameter under Prefer: handling=strict reaches the
// client as 400 with an OperationOutcome (FHIR R4 3.1.1.4.4).
func TestSearchParamErrorIs400OperationOutcome(t *testing.T) {
	w := httptest.NewRecorder()
	if !writeSearchParamError(w, &store.UnsupportedParamError{Msg: `modifier :contains is not supported on token parameter "status"`}) {
		t.Fatal("UnsupportedParamError was not handled")
	}
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, "OperationOutcome") {
		t.Errorf("body is not an OperationOutcome: %s", body)
	}
}
