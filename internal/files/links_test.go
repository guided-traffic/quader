package files

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// TestR_STOR_112_ALinkNeedsReadOfItsFileBesideDeploy: who may deploy to a path and not read its file makes no link there (Q-STOR-70150):
// the answer is the decision's own and the same for a path that holds no file, a remote repository and one that does not exist. He manages
// the links there, and a link of his opens nothing. Who may do both makes one. Unit tier, no body.
func TestR_STOR_112_ALinkNeedsReadOfItsFileBesideDeploy(t *testing.T) {
	const file = "inbox/report.pdf"
	svc := service(t, &store{byPath: map[string]items.Item{file: {ID: 9, Path: file, Kind: items.KindFile}}})
	var answers []string
	for _, tc := range []struct{ repo, path string }{
		{"generic-local", file}, {"generic-local", "inbox/none.pdf"}, {"generic-remote", file}, {"ghost", file},
	} {
		acc := &access{allow: true, unread: qr(tc.repo)}
		_, _, err := svc.LinkTarget(context.Background(), caller(acc), qr(tc.repo), tc.path)
		if errs.KindOf(err) != errs.NotFound || len(acc.decides) != 2 {
			t.Fatalf("%s/%s without read: %v after %d decisions, want the refusal of the second", tc.repo, tc.path, err, len(acc.decides))
		}
		answers = append(answers, err.Error())
	}
	if len(slices.Compact(answers)) != 1 {
		t.Errorf("the refusals differ: %q", answers)
	}

	depositor := caller(&access{allow: true, unread: qr("generic-local")})
	if may, err := svc.MayLink(context.Background(), depositor, qr("generic-local"), []string{file}); err != nil || !may[0] {
		t.Errorf("a depositor manages the links there: %v, %v", may, err)
	}
	if opens, err := svc.CreatorMayOpen(context.Background(), depositor, qr("generic-local"), []string{file}); err != nil || opens[0] {
		t.Errorf("a depositor's link opens its file: %v, %v", opens, err)
	}

	both := caller(&access{allow: true})
	if _, it, err := svc.LinkTarget(context.Background(), both, qr("generic-local"), file); err != nil || it.ID != 9 {
		t.Errorf("with read and deploy: %+v, %v", it, err)
	}
	if opens, err := svc.CreatorMayOpen(context.Background(), both, qr("generic-local"), []string{file}); err != nil || !opens[0] {
		t.Errorf("the link of who may do both: %v, %v", opens, err)
	}
}
