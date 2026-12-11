package managed

import (
	"context"
	"testing"
)

// TestR_TFP_013_OnlyAProvisioningTokenWithTheHeaderMarks is the rule of Q-TFP-29: the header marks only from a provisioning
// choice's token; the header of any other caller and a provisioning token without it mark nothing.
func TestR_TFP_013_OnlyAProvisioningTokenWithTheHeaderMarks(t *testing.T) {
	const id = "0b6a1f5e-3c55-4a8e-9a3c-6f1d2e7b8c90"
	cases := []struct {
		name         string
		header       string
		principal    string
		provisioning bool
		marks        bool
	}{
		{"a provisioning token with the header", HeaderTerraform, id, true, true},
		{"a provisioning token without it", "", id, true, false},
		{"a provisioning token with another value", "Terraform", id, true, false},
		{"another token with the header", HeaderTerraform, id, false, false},
		{"no principal", HeaderTerraform, "", true, false},
	}
	for _, c := range cases {
		w, ok := WriterOf(c.header, c.principal, c.provisioning)
		if ok != c.marks {
			t.Errorf("%s: marks %v, want %v", c.name, ok, c.marks)
		}
		if ok && w.PrincipalID != c.principal {
			t.Errorf("%s: writer %q, want %q", c.name, w.PrincipalID, c.principal)
		}
	}
}

// TestR_TFP_013_AWriteWithoutAWriterMarksNothing: MarkTx leaves a request without a writer alone, so every screen's, script's and
// other token's write keeps the marker it finds; a malformed key of a marking write is an error, not a silent skip.
func TestR_TFP_013_AWriteWithoutAWriterMarksNothing(t *testing.T) {
	ctx := context.Background()
	if err := MarkTx(ctx, nil, Project("p")); err != nil {
		t.Fatalf("no writer: %v", err)
	}
	if _, ok := WriterFrom(WithWriter(ctx, Writer{})); ok {
		t.Error("an empty writer marks")
	}
	marking := WithWriter(ctx, Writer{PrincipalID: "w"})
	if err := MarkTx(marking, nil, Object{Kind: KindMember, Key: "no-slash"}); err == nil {
		t.Error("a member key without its principal was accepted")
	}
	if err := MarkTx(marking, nil, Repository("x")); err == nil {
		t.Error("a repository key that is no ID was accepted")
	}
	if err := MarkTx(marking, nil, Object{Kind: "other"}); err == nil {
		t.Error("an unknown kind was accepted")
	}
}

func TestR_TFP_013_TheMarkerNamesThePrincipalAsTheAPIDoes(t *testing.T) {
	for kind, want := range map[string]string{
		"ci_mapping":      "ci:gitlab-main/provisioning:platform",
		"service_account": "sa:gitlab-main/provisioning:platform",
		"user":            "user:gitlab-main/provisioning:platform",
	} {
		if got := Ref(kind, "gitlab-main/provisioning:platform"); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
	if got := markerOf("ci_mapping", "a/provisioning:b", 1_700_000_000_000_000).LastWrite.Unix(); got != 1_700_000_000 {
		t.Errorf("last write %d, want 1700000000", got)
	}
}
