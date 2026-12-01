//go:build !windows

package incident

func openEvidencePlatform(target string) error {
	return ErrEvidenceOpenFailed
}
