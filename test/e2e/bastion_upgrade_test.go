//go:build e2e

package e2e

// The interface mismatch (R-BAS-028, R-BAS-049): the main installation is upgraded to a build with InterfaceVersion + 1.
// There is no build seam for the version: it is a constant. The builds here are the release binaries compiled with go build
// -overlay, which replaces internal/bastion/iface/version.go by a copy that says InterfaceVersion + 1 (nothing in the tree changes):
// quader into the release image as the tag guidedtraffic/quader:iface, and quader-bastion into the Bastion's image as
// guidedtraffic/quader-bastion:iface (Q-BAS-111, R-BAS-001). The main installation is given the first as QUADER_IMAGE, the Bastion the
// second as QUADER_BASTION_IMAGE, the images the profile scripts run (Q-HA-489); the scripts refuse an image among their extra helm
// arguments, which helm would drop.

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

const (
	basIfaceTag          = "iface"
	basIfaceImage        = "guidedtraffic/quader:" + basIfaceTag
	basIfaceBastionImage = "guidedtraffic/quader-bastion:" + basIfaceTag
)

// upBastionImage is the Bastion's image under test, the one `make image-bastion` builds and deploy/dev/bastion.sh loads;
// deploy/dev/e2e.sh sets QUADER_BASTION_IMAGE to the checkout's tag (deploy/dev/dev-tag.sh), and the default is the main checkout's.
func upBastionImage() string {
	if v := os.Getenv("QUADER_BASTION_IMAGE"); v != "" {
		return v
	}
	return "guidedtraffic/quader-bastion:dev"
}

// The build of the two images of the mismatch takes one and a half minutes. TestBastion_R_BAS_049_MainUnreachable starts it before it
// waits out the grace period, when this run selects TestBastion_R_BAS_049_InterfaceMismatch; the mismatch waits for it, and starts it
// itself when nothing did.
var ifaceBuild struct {
	once sync.Once
	done chan struct{}
	err  error
}

// startIfaceBuild begins buildIfaceImages in the background, once per run.
func startIfaceBuild() {
	ifaceBuild.once.Do(func() {
		ifaceBuild.done = make(chan struct{})
		go func() {
			defer close(ifaceBuild.done)
			ifaceBuild.err = buildIfaceImages()
		}()
	})
}

// waitIfaceImages returns when both images of the mismatch are built and loaded.
func waitIfaceImages(t testing.TB) {
	t.Helper()
	startIfaceBuild()
	<-ifaceBuild.done
	if ifaceBuild.err != nil {
		t.Fatal(ifaceBuild.err)
	}
}

// selected says whether this run's -run and -skip select the top-level test name. Only the first element of a pattern is read: a
// wrong answer costs a build that nobody waits for, or a mismatch that builds its images itself.
func selected(name string) bool {
	if f := flag.Lookup("test.run"); f != nil && f.Value.String() != "" {
		if re, err := regexp.Compile(strings.Split(f.Value.String(), "/")[0]); err == nil && !re.MatchString(name) {
			return false
		}
	}
	// a -skip with a slash skips subtests, not the test itself
	if f := flag.Lookup("test.skip"); f != nil && f.Value.String() != "" && !strings.Contains(f.Value.String(), "/") {
		if re, err := regexp.Compile(f.Value.String()); err == nil && re.MatchString(name) {
			return false
		}
	}
	return true
}

// buildIfaceImages builds guidedtraffic/quader:iface from the release image and guidedtraffic/quader-bastion:iface from the Bastion's
// image, each with its binary of the overlay, and loads both into the kind cluster.
func buildIfaceImages() error {
	src, err := os.ReadFile(filepath.Join(cfg.repo, "internal/bastion/iface/version.go"))
	if err != nil {
		return err
	}
	from := fmt.Sprintf("const InterfaceVersion = %d", iface.InterfaceVersion)
	if !strings.Contains(string(src), from) {
		return fmt.Errorf("internal/bastion/iface/version.go no longer holds %q: adapt the overlay of the mismatch scenario", from)
	}
	tmp, err := os.MkdirTemp("", "quader-e2e-iface-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	version := filepath.Join(tmp, "version.go")
	if err := os.WriteFile(version, []byte(strings.Replace(string(src), from, fmt.Sprintf("const InterfaceVersion = %d", iface.InterfaceVersion+1), 1)), 0o644); err != nil {
		return err
	}
	// the embedded OpenAPI document names the interface version of the operations and the main installation refuses to start when it
	// differs from the constant (internal/api/v1/document.go), so the copy that is embedded says the next version as well
	doc, err := os.ReadFile(filepath.Join(cfg.repo, "internal/api/v1/openapi.yaml"))
	if err != nil {
		return err
	}
	docPath := filepath.Join(tmp, "openapi.yaml")
	if err := os.WriteFile(docPath, []byte(strings.ReplaceAll(string(doc), fmt.Sprintf("x-quader-bastion-interface: %d", iface.InterfaceVersion), fmt.Sprintf("x-quader-bastion-interface: %d", iface.InterfaceVersion+1))), 0o644); err != nil {
		return err
	}
	overlay, _ := json.Marshal(map[string]any{"Replace": map[string]string{
		filepath.Join(cfg.repo, "internal/bastion/iface/version.go"): version,
		filepath.Join(cfg.repo, "internal/api/v1/openapi.yaml"):      docPath,
	}})
	if err := os.WriteFile(filepath.Join(tmp, "overlay.json"), overlay, 0o644); err != nil {
		return err
	}
	run := func(env []string, name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir = cfg.repo
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, tail(string(out), 1500))
		}
		return nil
	}
	for _, img := range []struct{ binary, from, tag string }{
		{"quader", upImage(), basIfaceImage},
		{"quader-bastion", upBastionImage(), basIfaceBastionImage},
	} {
		dir := filepath.Join(tmp, "ctx", img.binary)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := run([]string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + runtime.GOARCH}, "go", "build", "-overlay", filepath.Join(tmp, "overlay.json"),
			"-trimpath", "-buildvcs=false", "-o", filepath.Join(dir, img.binary), "./cmd/"+img.binary); err != nil {
			return err
		}
		dockerfile := "FROM " + img.from + "\nCOPY " + img.binary + " /usr/local/bin/" + img.binary + "\n"
		if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
			return err
		}
		if err := run(nil, "docker", "build", "-t", img.tag, dir); err != nil {
			return err
		}
		if err := run(nil, "kind", "load", "docker-image", img.tag, "--name", strings.TrimPrefix(cfg.kubeContext, "kind-")); err != nil {
			return err
		}
	}
	return nil
}

// upMainTry runs up.sh in the bastion profile with more environment (QUADER_HELM_EXTRA, or QUADER_IMAGE for another image); it
// returns when the rollout is done.
func upMainTry(env ...string) error {
	cmd := exec.Command(filepath.Join(os.Getenv("QUADER_E2E_DEV_DIR"), "up.sh"))
	cmd.Dir = cfg.repo
	cmd.Env = append(append(os.Environ(), "QUADER_PROFILE=bastion", "QUADER_HELM_EXTRA="), env...)
	out, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(cfg.out, "profile-bastion-upgrade.log"), out, 0o644)
	if err != nil {
		return fmt.Errorf("up.sh: %w\n%s", err, tail(string(out), 2000))
	}
	return nil
}

// upMain is upMainTry for a test, followed by the wait until the api and packages pods have settled.
func upMain(t testing.TB, env ...string) {
	t.Helper()
	if err := upMainTry(env...); err != nil {
		t.Fatal(err)
	}
	waitServingSettled(t)
}

// basMismatch reads the mismatch gauge and the version the main installation reported, per replica.
func basMismatch(t testing.TB, s *basSite) (mismatch []float64, mainVersion []float64) {
	t.Helper()
	for _, p := range basReadyPods(t, s) {
		m := basMetrics(t, p.Name)
		mismatch = append(mismatch, m["quader_bastion_interface_mismatch"])
		mainVersion = append(mainVersion, m[`quader_bastion_interface_version{side="main"}`])
	}
	return
}

// TestBastion_R_BAS_049_InterfaceMismatch: the main installation at InterfaceVersion + 1 makes both replicas report the
// mismatch (the gauge QuaderBastionInterfaceMismatch reads stays 1 for its `for: 1m`), the Bastion serves warm content for the
// grace period, and when the Bastion is upgraded as well the mismatch clears and cold requests succeed.
func TestBastion_R_BAS_049_InterfaceMismatch(t *testing.T) {
	env := basFx(t)
	site := env.bkt
	waitIfaceImages(t)
	cold := "bas" + env.run + "-cold-mismatch"
	env.publishNPM(t, basNPMRepo, cold, "1.0.0", nil)
	setN := env.npmSets["pnpm"]
	c := env.npmClient(t, "pnpm", 0, "mismatch", env.full.Token)
	dir := env.basNPMProject(t, c, setN, "mismatch", site)

	t.Cleanup(func() {
		// The main installation and the Bastion return to the builds under test side by side: a Bastion's readiness is its cache's,
		// and a replica that meets the other version on the way handshakes again at its next poll.
		bastion := make(chan error, 1)
		go func() {
			out, err := basScriptTry("install", site.variant)
			if err != nil {
				err = fmt.Errorf("restoring the Bastion: %w\n%s", err, tail(out, 1000))
			}
			bastion <- err
		}()
		mainErr := upMainTry()
		if err := <-bastion; err != nil {
			t.Error(err)
		}
		if mainErr != nil {
			t.Fatal(mainErr)
		}
		waitServingSettled(t)
		waitFor(t, "the mismatch to be gone after the restore", 3*time.Minute, 2*time.Second, func() bool { m, _ := basMismatch(t, site); return allEqual(m, 0) })
	})

	c.basInstall(t, dir, setN)
	// The rollout of the main installation takes longer than the grace period, and an answer is renewed by use: a client keeps
	// installing until the mismatch is seen, so that the answers the grace period extends are those of the last moments before it.
	stopLoop, loopDone := make(chan struct{}), make(chan struct{})
	// every install of the loop is recorded, so that a refusal of the grace period's install can be told from answers that were
	// never warm: the loop's own results say whether the cache was filled by the moment the mismatch began
	type loopInstall struct {
		start, end time.Time
		code       int
	}
	var installs []loopInstall
	go func() {
		defer close(loopDone)
		for {
			select {
			case <-stopLoop:
				return
			default:
			}
			in := loopInstall{start: time.Now()}
			// The store below $HOME/.local too: a client that has the versions in its store installs them without a
			// request, and then nothing keeps the Bastion's answers fresh (the loop's installs took 0 s in run
			// 41714935482, and the grace-period install met expired answers).
			c.wipeAll(dir)
			in.code = c.run(dir, c.frozenInstall()...).Code
			in.end = time.Now()
			installs = append(installs, in)
			time.Sleep(10 * time.Second)
		}
	}()
	rollout := make(chan error, 1)
	go func() { rollout <- upMainTry("QUADER_IMAGE=" + basIfaceImage) }()
	// the moment both replicas report the mismatch, the answers the loop obtained a moment ago are the ones the grace period extends
	waitFor(t, "both replicas to report the interface mismatch", 6*time.Minute, time.Second, func() bool {
		m, v := basMismatch(t, site)
		return allEqual(m, 1) && allEqual(v, float64(iface.InterfaceVersion+1))
	})
	mismatchAt := time.Now()
	close(stopLoop)
	<-loopDone
	seen := time.Now()
	var history strings.Builder
	lastOK := time.Time{}
	for _, in := range installs {
		fmt.Fprintf(&history, "  install %s to %s (%s): exit %d\n", in.start.Format("15:04:05"), in.end.Format("15:04:05"), in.end.Sub(in.start).Round(time.Second), in.code)
		if in.code == 0 {
			lastOK = in.end
		}
	}
	t.Logf("installs of the loop (the mismatch was seen at %s):\n%s", mismatchAt.Format("15:04:05"), history.String())
	if !t.Run("the Bastion serves warm content during the grace period", func(t *testing.T) {
		c.basInstall(t, dir, setN)
	}) {
		basDumpLogs(t, "grace-period")
		if lastOK.IsZero() {
			t.Errorf("no install of the loop succeeded, the cache was never warm through this client:\n%s", history.String())
		} else {
			t.Errorf("the last successful install of the loop ended %s before both replicas reported the mismatch and %s before the grace-period install began (answer period %s, grace period %s):\n%s",
				mismatchAt.Sub(lastOK).Round(time.Second), seen.Sub(lastOK).Round(time.Second), basAnswerPeriod, basGrace, history.String())
		}
	}
	if err := <-rollout; err != nil {
		t.Fatal(err)
	}
	waitServingSettled(t)
	waitFor(t, "the mismatch to be steady on both replicas", 2*time.Minute, time.Second, func() bool {
		m, v := basMismatch(t, site)
		return allEqual(m, 1) && allEqual(v, float64(iface.InterfaceVersion+1))
	})
	seen = time.Now()
	t.Run("the gauge of QuaderBastionInterfaceMismatch stays 1 for its `for` of one minute", func(t *testing.T) {
		for time.Since(seen) < 65*time.Second {
			m, v := basMismatch(t, site)
			if !allEqual(m, 1) || !allEqual(v, float64(iface.InterfaceVersion+1)) {
				t.Fatalf("quader_bastion_interface_mismatch %v, main version %v after %s", m, v, time.Since(seen).Round(time.Second))
			}
			for _, p := range basReadyPods(t, site) {
				if basMetrics(t, p.Name)[`quader_bastion_interface_version{side="bastion"}`] != float64(iface.InterfaceVersion) {
					t.Fatalf("%s: the Bastion's own version is not 1", p.Name)
				}
			}
			time.Sleep(5 * time.Second)
		}
	})
	t.Run("a cold request is refused while the versions differ", func(t *testing.T) {
		if r := site.get(t, env.full.Token, npmDocPath(cold)); r.Status != 503 {
			t.Errorf("a cold package at a mismatching main installation: %s, want 503", r)
		}
	})

	// the Bastion is upgraded as well
	out, err := basScriptTryEnv([]string{"QUADER_BASTION_IMAGE=" + basIfaceBastionImage}, "install", site.variant)
	if err != nil {
		t.Fatalf("upgrading the Bastion: %v\n%s", err, tail(out, 1500))
	}
	waitFor(t, "the mismatch to clear after the Bastion's upgrade", 2*time.Minute, time.Second, func() bool {
		m, v := basMismatch(t, site)
		return len(m) == 2 && allEqual(m, 0) && allEqual(v, float64(iface.InterfaceVersion+1)) && allEqual(basReachable(t, site), 1)
	})
	site.get(t, env.full.Token, npmDocPath(cold)).want(t, "a cold package after the Bastion's upgrade", 200)
	fmt.Fprintln(os.Stderr, "e2e: interface mismatch cleared after the Bastion's upgrade")
}

// basScriptTryEnv is basScriptTry with more environment.
func basScriptTryEnv(env []string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(cfg.repo, "deploy/dev/bastion.sh"), args...)
	cmd.Dir = cfg.repo
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(cfg.out, "bastion-"+strings.Join(args, "-")+"-env.log"), out, 0o644)
	return string(out), err
}
