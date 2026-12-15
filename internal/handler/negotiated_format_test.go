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
)

func TestNegotiatedFormatAcceptCaseInsensitive(t *testing.T) {
	cases := map[string]string{
		"Application/FHIR+XML":  "xml",
		"APPLICATION/XML":       "xml",
		"Text/Turtle":           "turtle",
		"Application/FHIR+JSON": "json",
	}
	for accept, want := range cases {
		r := httptest.NewRequest("GET", "/fhir/r4/Patient/1", nil)
		r.Header.Set("Accept", accept)
		if got := negotiatedFormat(r); got != want {
			t.Errorf("Accept=%q -> %q, want %q", accept, got, want)
		}
	}
}

func TestNegotiatedFormatRespectsAcceptQValues(t *testing.T) {
	cases := map[string]string{
		// The client prefers JSON and offers XML as a fallback.
		"application/fhir+json;q=1.0, application/fhir+xml;q=0.5": "json",
		// XML is explicitly unacceptable.
		"application/fhir+xml;q=0, application/fhir+json": "json",
		// XML genuinely preferred over JSON.
		"application/fhir+xml;q=0.9, application/fhir+json;q=0.4": "xml",
		// Turtle beats a low-priority JSON.
		"text/turtle;q=0.8, application/fhir+json;q=0.2": "turtle",
		// Equal weights keep the server default, JSON.
		"application/fhir+xml;q=0.5, application/fhir+json;q=0.5": "json",
		// Whitespace around the parameter is allowed.
		"application/fhir+json; q=0.3, application/fhir+xml; q=0.7": "xml",
		// A single acceptable type is still honoured.
		"application/fhir+xml": "xml",
		// An explicit q=0 exclusion survives a wildcard that also matches it: the
		// specific range decides, so JSON is out and the wildcard's other formats
		// are still on offer.
		"application/fhir+json;q=0, */*": "xml",
		"application/fhir+xml;q=0, */*":  "json",
		// A wildcard on its own is fine, and equal weights keep JSON.
		"*/*": "json",
		// A specific acceptable range outranks a wildcard that rejects everything.
		"application/fhir+json;q=1.0, */*;q=0": "json",
	}
	for accept, want := range cases {
		r := httptest.NewRequest("GET", "/fhir/r4/Patient/1", nil)
		r.Header.Set("Accept", accept)
		if got := negotiatedFormat(r); got != want {
			t.Errorf("Accept=%q -> %q, want %q", accept, got, want)
		}
	}
}

// A client that offers only formats the server cannot produce gets 406, not JSON.
// http.html: "406 Not Acceptable is the appropriate response when the Accept header
// requests a format that the server does not support".
func TestNegotiatedFormatRejectsUnacceptableAccept(t *testing.T) {
	for _, accept := range []string{
		"application/pdf",
		"text/html",
		"application/fhir+xml;q=0, application/fhir+json;q=0",
		"*/*;q=0",
	} {
		r := httptest.NewRequest("GET", "/fhir/r4/Patient/1", nil)
		r.Header.Set("Accept", accept)
		if got := negotiatedFormat(r); got != "" {
			t.Errorf("Accept=%q -> %q, want no acceptable format", accept, got)
		}
	}
	// No Accept header at all is not a rejection: any format will do.
	if got := negotiatedFormat(httptest.NewRequest("GET", "/fhir/r4/Patient/1", nil)); got != "json" {
		t.Errorf("no Accept header -> %q, want json", got)
	}
}

func TestWriteFHIRReturns406WhenNothingIsAcceptable(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/fhir/r4/Patient/1", nil)
	r.Header.Set("Accept", "application/pdf")
	writeFHIR(w, r, http.StatusOK, map[string]any{"resourceType": "Patient", "id": "1"})
	if w.Code != http.StatusNotAcceptable {
		t.Fatalf("status = %d, want 406", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, "OperationOutcome") {
		t.Errorf("body is not an OperationOutcome: %s", body)
	}
}

// The pre-STU3 media types keep the format they had before q-values were honoured:
// http.html says servers MAY support them and are encouraged to do so.
func TestNegotiatedFormatLegacyMediaTypes(t *testing.T) {
	cases := map[string]string{
		"application/xml+fhir":  "xml",
		"application/json+fhir": "json",
		"application/xml+fhir;q=0.9, application/fhir+json;q=0.2": "xml",
	}
	for accept, want := range cases {
		r := httptest.NewRequest("GET", "/fhir/r4/Patient/1", nil)
		r.Header.Set("Accept", accept)
		if got := negotiatedFormat(r); got != want {
			t.Errorf("Accept=%q -> %q, want %q", accept, got, want)
		}
	}
}

// _format overrides content negotiation (http.html), so a format the server cannot
// produce is refused the same way an unsupported Accept is, rather than falling
// through to JSON.
func TestNegotiatedFormatFormatParam(t *testing.T) {
	cases := map[string]string{
		"pdf":                   "",
		"application/pdf":       "",
		"xml":                   "xml",
		"json":                  "json",
		"ttl":                   "turtle",
		"application/fhir+json": "json",
		"application/xml+fhir":  "xml",
	}
	for f, want := range cases {
		r := httptest.NewRequest("GET", "/fhir/r4/Patient/1?_format="+f, nil)
		if got := negotiatedFormat(r); got != want {
			t.Errorf("_format=%q -> %q, want %q", f, got, want)
		}
	}
}

func TestWriteFHIRReturns406ForUnsupportedFormatParam(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/fhir/r4/Patient/1?_format=pdf", nil)
	writeFHIR(w, r, http.StatusOK, map[string]any{"resourceType": "Patient", "id": "1"})
	if w.Code != http.StatusNotAcceptable {
		t.Fatalf("status = %d, want 406", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, "OperationOutcome") {
		t.Errorf("body is not an OperationOutcome: %s", body)
	}
}

// The $export kick-off can only produce application/fhir+json, so the same
// weights have to decide it: a range that excludes JSON with q=0 is not an
// allowance, and a wildcard does not re-admit what a specific range excluded.
func TestAcceptsFHIRJSONHonoursWeights(t *testing.T) {
	cases := map[string]bool{
		"application/fhir+json":     true,
		"application/json":          true,
		"application/*":             true,
		"*/*":                       true,
		"application/fhir+xml":      false,
		"application/fhir+json;q=0": false,
		"application/fhir+json;q=0, application/fhir+xml":         false,
		"application/fhir+json;q=0, */*":                          false,
		"text/html, application/fhir+json;q=0.5":                  true,
		"application/fhir+json;q=0.4, application/fhir+xml;q=0.9": true,
	}
	for accept, want := range cases {
		if got := acceptsFHIRJSON(accept); got != want {
			t.Errorf("acceptsFHIRJSON(%q) = %v, want %v", accept, got, want)
		}
	}
}
