//go:build !windows && !darwin

package incident

func openEvidencePlatform(target string) error {
	return ErrEvidenceOpenFailed
}
