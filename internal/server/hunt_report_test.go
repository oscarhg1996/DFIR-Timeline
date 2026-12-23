package server

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/report"
)

func TestHuntPDFExport(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	record := createMutationTestHunt(t, f)

	path := "/api/hunts/" +
		record.ID + "/export/pdf"

	for _, mode := range []report.HuntReportMode{
		report.HuntReportExecutive,
		report.HuntReportTechnical,
	} {
		response := f.valid(
			http.MethodPost,
			path,
			mutationBody(
				t, record.Revision,
				"export",
				huntPDFExportInput{
					Confirm: true,
					Mode:    mode,
				},
			),
		)

		if response.Code != http.StatusOK {
			t.Fatalf(
				"export failed: %d %s",
				response.Code, response.Body.String(),
			)
		}

		if response.Header().Get("Content-Type") !=
			"application/pdf" {
			t.Fatal("incorrect PDF content type")
		}

		if !bytes.HasPrefix(
			response.Body.Bytes(),
			[]byte("%PDF-"),
		) {
			t.Fatal("invalid PDF response")
		}

		if response.Header().Get("Cache-Control") !=
			"no-store" {
			t.Fatal("PDF cache protection missing")
		}
	}

	saved, err := f.store.Get(record.ID)

	if err != nil || saved.Revision != record.Revision {
		t.Fatal("PDF export changed stored investigation")
	}
}

func TestHuntPDFRequiresConfirmation(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	record := createMutationTestHunt(t, f)

	response := f.valid(
		http.MethodPost,
		"/api/hunts/"+record.ID+"/export/pdf",
		mutationBody(
			t, record.Revision,
			"export",
			huntPDFExportInput{
				Confirm: false,
				Mode:    report.HuntReportExecutive,
			},
		),
	)

	if response.Code != http.StatusBadRequest {
		t.Fatal("unconfirmed export accepted")
	}
}

func TestHuntPDFRejectsStaleRevision(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	record := createMutationTestHunt(t, f)

	response := f.valid(
		http.MethodPost,
		"/api/hunts/"+record.ID+"/export/pdf",
		mutationBody(
			t, record.Revision+1,
			"export",
			huntPDFExportInput{
				Confirm: true,
				Mode:    report.HuntReportExecutive,
			},
		),
	)

	if response.Code != http.StatusConflict {
		t.Fatal("stale PDF export accepted")
	}
}

func TestHuntPDFExportSecurity(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	record := createMutationTestHunt(t, f)

	path := "/api/hunts/" + record.ID + "/export/pdf"

	body := mutationBody(
		t, record.Revision,
		"export",
		huntPDFExportInput{
			Confirm: true,
			Mode:    report.HuntReportTechnical,
		},
	)

	response := f.request(
		http.MethodPost, path, body,
		"",
		"http://"+huntTestHost,
		"application/json",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated PDF export accepted")
	}

	response = f.request(
		http.MethodPost, path, body,
		f.token,
		"",
		"application/json",
	)

	if response.Code != http.StatusForbidden {
		t.Fatal("PDF export without origin accepted")
	}
}
