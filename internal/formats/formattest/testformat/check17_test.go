package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_STOR_012_KitCheck17LostContent: a download whose stored object is lost answers 503 with Retry-After while the object is missing
// and 500 blob_unreadable when every stored copy is damaged, each with its code and sentence in the format's error shape, on a local repository and on a remote whose engine cannot fill its lost copy, never the 404 of a
// file that does not exist and never a byte of the item (storage.md R-STOR-012, repositories-and-proxy.md R-REPO-025, Q-REPO-202). The
// test format passes check 17, and a tarball route that answers a lost object 404 fails it and no other check. That npm, NuGet, OCI,
// Debian, Ansible Galaxy, generic and the ClamAV definitions pass it is each format's TestR_ARCH_010_Conformance.
func TestR_STOR_012_KitCheck17LostContent(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	base := sharedFixture()
	t.Run("R-STOR-012 the test format passes check 17", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.New(), base, formattest.CheckMalware)
		if got := strings.Join(rep.Result(formattest.CheckMalware).Failures, "\n"); got != "" {
			t.Fatalf("check 17 fails:\n%s", got)
		}
	})
	t.Run("R-REPO-025 a tarball route that answers a lost object 404 fails check 17 and no other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.LostAsNotFound), base, notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckMalware}) {
			t.Fatalf("failed checks = %v, want [17]:\n%v", failed, rep)
		}
		got := strings.Join(rep.Result(formattest.CheckMalware).Failures, "\n")
		for _, want := range []string{
			`route tf.tarball.get answered 404 to a missing object, want 503`,
			`route tf.tarball.get answered 404 to every stored copy damaged, want 500`,
			`the remote's file left-pad/-/left-pad-1.0.0.tgz: route tf.tarball.get answered 404 to a lost copy the engine cannot fill, want 503`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("failures do not say %q:\n%s", want, got)
			}
		}
	})
}

// TestR_STOR_055_KitCheck17SaysWhyAStoredFileCannotBeRead: the answer for a file without a readable stored copy reaches a format's
// client with its code and its sentence, which names the request ID, in the format's declared error shape (storage.md R-STOR-055,
// Q-STOR-847). A tarball route that renders it with a sentence of its own fails check 17 and no other check. That every format passes
// it is each format's TestR_ARCH_010_Conformance.
func TestR_STOR_055_KitCheck17SaysWhyAStoredFileCannotBeRead(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	rep := formattest.EvaluateChecks(testformat.With(testformat.HidesLostReason), sharedFixture(), notInspect...)
	if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckMalware}) {
		t.Fatalf("failed checks = %v, want [17]:\n%v", failed, rep)
	}
	got := strings.Join(rep.Result(formattest.CheckMalware).Failures, "\n")
	for _, want := range []string{
		`content case "tarball": route tf.tarball.get answered blob_unreadable with the code "blob_unreadable" and the detail "The download failed." in the shape problem, want "blob_unreadable" and "Every stored copy of this file is damaged in Quader's storage`,
		`(request ID 4bf92f3577b34da6a3ce929d0e0e4736).`,
		`route tf.tarball.get answered content_unavailable with the code "content_unavailable" and the detail "The download failed."`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("failures do not say %q:\n%s", want, got)
		}
	}
}

// TestR_VULN_016_KitCheck17RefusalsOfTheVulnerabilityBlock: the refusal of a version a finding blocks and of one whose advisory data
// is missing reaches a format's client as the gate builds it, 403 with Cache-Control: no-store, in the format's declared error shape
// with the gate's code and sentence, and no byte of the item (vulnerability-scanning.md R-VULN-016). The test format passes check 17
// (TestR_STOR_012_KitCheck17LostContent), and a tarball route that answers a refusal of its download with a sentence of its own fails
// it and no other check. That npm, NuGet (one line "vulnerability_blocked: Quader blocked …"), OCI, Debian, Ansible Galaxy, generic and
// the ClamAV definitions pass it is each format's TestR_ARCH_010_Conformance.
func TestR_VULN_016_KitCheck17RefusalsOfTheVulnerabilityBlock(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	rep := formattest.EvaluateChecks(testformat.With(testformat.RewordsGateRefusals), sharedFixture(), notInspect...)
	if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckMalware}) {
		t.Fatalf("failed checks = %v, want [17]:\n%v", failed, rep)
	}
	got := strings.Join(rep.Result(formattest.CheckMalware).Failures, "\n")
	for _, want := range []string{
		`content case "tarball": route tf.tarball.get answered vulnerability_blocked with the code "forbidden" and the detail "The download was refused." in the shape problem, want "vulnerability_blocked" and "Quader blocked left-pad@1.0.0 in web/repo: malicious package (MAL-2026-1234). Details: https://quader.example/ui/vulnerabilities/findings/7"`,
		`content case "tarball": route tf.tarball.get answered vulnerability_data_missing with the code "forbidden"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("failures do not say %q:\n%s", want, got)
		}
	}
}
