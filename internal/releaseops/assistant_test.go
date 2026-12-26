package releaseops

import (
	"slices"
	"starafter/internal/operator"
	"testing"
)

func TestApprovalTargets(t *testing.T) {
	list, e := targets("all")
	if e != nil || len(list) != 9 || !slices.IsSorted(list) {
		t.Fatal(list, e)
	}
	for _, bad := range []string{"", "linux", "starafter/macos", "starafter/linux,starafter/linux", "all,starafter/darwin", "starafter/linux\nx", "starafter/../../windows"} {
		if _, err := targets(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	p := Plan{Tag: "v1.2.3", Slot: "A", Commit: "reviewed", Targets: list, Expires: 1000}
	digest := p.Digest()
	for _, change := range []func(*Plan){func(q *Plan) { q.Commit = "other" }, func(q *Plan) { q.Expires++ }, func(q *Plan) { q.Targets = list[:1] }, func(q *Plan) { q.Slot = "B" }, func(q *Plan) { q.Policy = "replaced" }, func(q *Plan) { q.Gate.Admin = true }} {
		q := p
		change(&q)
		if q.Digest() == digest {
			t.Fatal("unbound approval field")
		}
	}
}
func TestReleaseRequiresConsent(t *testing.T) {
	a := App()
	for _, act := range a.Actions {
		if act.High {
			if _, e := a.Run(act.ID, nil, "en", nil); e != operator.Cancel {
				t.Fatal(act.ID, e)
			}
		}
	}
}
