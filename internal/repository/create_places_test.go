package repository

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

type placeKey struct{}

// recordPlaces registers a place for each format that notes who waits and who gives back; the wait for refused fails.
func recordPlaces(t *testing.T, refused string, formats ...string) *[]string {
	t.Helper()
	resetCreatePlaces()
	t.Cleanup(resetCreatePlaces)
	var got []string
	for _, f := range formats {
		RegisterCreatePlace(f, func(ctx context.Context, class string) (context.Context, func(), error) {
			if f == refused {
				return ctx, func() {}, errRefusedPlace
			}
			got = append(got, "wait "+f+" "+class)
			return context.WithValue(ctx, placeKey{}, f), func() { got = append(got, "give "+f+" "+class) }, nil
		})
	}
	return &got
}

var errRefusedPlace = errors.New("the request is over")

// noteRunner is a database that notes each transaction beside the waits and runs fn in none.
type noteRunner struct {
	got   *[]string
	panic bool
}

var errNoDatabase = errors.New("no database")

func (r noteRunner) InTx(ctx context.Context, _ func(meta.Tx) error) error {
	held, _ := ctx.Value(placeKey{}).(string)
	*r.got = append(*r.got, "transaction under "+held)
	if r.panic {
		panic("the write failed")
	}
	return errNoDatabase
}

// TestR_REPO_080_ACreationHasItsPlaceBeforeItsTransaction: a creation waits for the place of its first key before its transaction opens, runs
// it under that place and gives it back on every way out (Q-REPO-234540). One that gets none opens no transaction.
func TestR_REPO_080_ACreationHasItsPlaceBeforeItsTransaction(t *testing.T) {
	body := []byte(`{"key":"all","class":"virtual","format":"apk"}`)
	want := []string{"wait apk virtual", "transaction under apk", "give apk virtual"}
	t.Run("the transaction fails", func(t *testing.T) {
		got := recordPlaces(t, "", "apk")
		_, err := (&Service{run: noteRunner{got: got}}).Create(context.Background(), Caller{}, "p", body)
		if !errors.Is(err, errNoDatabase) || !slices.Equal(*got, want) {
			t.Errorf("%v, %q, want %q", err, *got, want)
		}
	})
	t.Run("the transaction panics", func(t *testing.T) {
		got := recordPlaces(t, "", "apk")
		func() {
			defer func() { _ = recover() }()
			_, _ = (&Service{run: noteRunner{got: got, panic: true}}).Create(context.Background(), Caller{}, "p", body)
		}()
		if !slices.Equal(*got, want) {
			t.Errorf("%q, want %q", *got, want)
		}
	})
	t.Run("no place", func(t *testing.T) {
		got := recordPlaces(t, "apk", "apk")
		_, err := (&Service{run: noteRunner{got: got}}).Create(context.Background(), Caller{}, "p", body)
		if !errors.Is(err, errRefusedPlace) || len(*got) != 0 {
			t.Errorf("%v, %q, want the wait's own error and no transaction", err, *got)
		}
	})
}

// TestR_REPO_080_AWriteWaitsForEveryRepositoryItCreates: a batch, a set and the reconcile of the project upstream wait for the repositories
// they create, and a wait that fails gives back what was taken before it.
func TestR_REPO_080_AWriteWaitsForEveryRepositoryItCreates(t *testing.T) {
	entries := []BatchCreate{
		{Body: []byte(`{"key":"a","class":"local","format":"apk"}`)},
		{Body: []byte(`{"key":"b","class":"local","format":"npm"}`)},
		{Body: []byte(`{"key":`)},
		{Err: errors.New("refused before")},
		{Body: []byte(`{"key":"c","class":"virtual","format":"hex"}`)},
	}
	for name, tc := range map[string]struct {
		hold Hold
		want []string
	}{
		"a batch": {HoldBatchCreate(entries), []string{"wait apk local", "wait hex virtual", "give apk local", "give hex virtual"}},
		"a set": {HoldQuickSetup("hex"), []string{
			"wait hex local", "wait hex remote", "wait hex virtual", "give hex local", "give hex remote", "give hex virtual",
		}},
		"the reconcile": {HoldDeclared([]wellknown.Declaration{
			{Format: "hex", Class: "remote"}, {Format: "apk", Class: "local"}, {Format: "npm", Class: "remote"},
		}), []string{"wait hex remote", "wait apk local", "give hex remote", "give apk local"}},
		"an undecodable document": {HoldCreate([]byte(`[]`)), nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := recordPlaces(t, "", "apk", "hex")
			_, give, err := tc.hold(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			give()
			give()
			if !slices.Equal(*got, tc.want) {
				t.Errorf("%q, want %q", *got, tc.want)
			}
		})
	}
	t.Run("the second wait fails", func(t *testing.T) {
		got := recordPlaces(t, "hex", "apk", "hex")
		ctx, give, err := HoldBatchCreate(entries)(context.Background())
		give()
		if want := []string{"wait apk local", "give apk local"}; !errors.Is(err, errRefusedPlace) || ctx.Value(placeKey{}) != nil || !slices.Equal(*got, want) {
			t.Errorf("%v, %q, want %q", err, *got, want)
		}
	})
}

// TestR_REPO_080_ASwitchOnWaitsForTheRepositoriesThatAreOff: a write that switches on a preset waits for its place when the preset is
// switched off, whose key it may make (Q-REPO-249560), and for no other; the switching on of all waits for every one that is off. A
// database that does not answer ends the write before anything is waited for.
func TestR_REPO_080_ASwitchOnWaitsForTheRepositoriesThatAreOff(t *testing.T) {
	s := &Service{cat: catalog.Default()}
	rows := []q.Repository{
		{Key: "a-on", Class: "remote", Format: "hex", Config: []byte(`{}`)},
		{Key: "b-off", Class: "remote", Format: "hex", Config: []byte(`{"disabled":true}`)},
		{Key: "c-off", Class: "remote", Format: "npm", Config: []byte(`{"disabled":true}`)},
	}
	for key, want := range map[string][]string{
		"a-on": nil, "absent": nil, "c-off": nil,
		"b-off": {"wait hex remote", "give hex remote"},
		"":      {"wait hex remote", "give hex remote"},
	} {
		got := recordPlaces(t, "", "hex")
		_, give, err := hold(context.Background(), s.switchedOff(rows, key))
		if err != nil {
			t.Fatal(err)
		}
		give()
		if !slices.Equal(*got, want) {
			t.Errorf("%q: %q, want %q", key, *got, want)
		}
	}
	got := recordPlaces(t, "", "hex")
	s.run = noteRunner{got: got}
	for name, write := range map[string]func() error{
		"the switch": func() error {
			_, err := s.SetUpstreamState(context.Background(), Caller{}, "b-off", true)
			return err
		},
		"the switch of all": func() error {
			_, _, err := s.HoldSwitchOnAll()(context.Background())
			return err
		},
	} {
		*got = nil
		if err := write(); !errors.Is(err, errNoDatabase) || !slices.Equal(*got, []string{"transaction under "}) {
			t.Errorf("%s: %v, %q, want the read that failed alone", name, err, *got)
		}
	}
}

func TestCreatePlaceRegisteredTwicePanics(t *testing.T) {
	recordPlaces(t, "", "apk")
	defer func() {
		if recover() == nil {
			t.Fatal("a second registration did not panic")
		}
	}()
	RegisterCreatePlace("apk", func(ctx context.Context, _ string) (context.Context, func(), error) { return ctx, func() {}, nil })
}
