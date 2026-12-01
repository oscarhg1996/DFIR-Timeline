package incident

import "testing"

func TestEvidenceOpeningPolicy(t *testing.T) {
	allowed := []string{
		"Email.txt",
		"Trace.csv",
		"Investigation.pdf",
		"Screenshot.PNG",
		"Image.jpeg",
		"Endpoint.log",
	}

	blocked := []string{
		"malware.exe",
		"payload.dll",
		"script.ps1",
		"script.js",
		"script.vbs",
		"command.cmd",
		"command.bat",
		"shortcut.lnk",
		"website.url",
		"application.msi",
		"document.docm",
		"document.html",
		"archive.zip",
		"message.eml",
		"invoice.pdf.exe",
		"unknown",
	}

	for _, name := range allowed {
		t.Run(name, func(t *testing.T) {
			if !permittedEvidenceExtension(name) {
				t.Fatal("expected permitted extension")
			}
		})
	}

	for _, name := range blocked {
		t.Run(name, func(t *testing.T) {
			if permittedEvidenceExtension(name) {
				t.Fatal("unexpected permitted extension")
			}
		})
	}
}
