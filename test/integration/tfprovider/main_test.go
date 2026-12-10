//go:build integration

// Package tfprovider runs the acceptance tests of Quader's Terraform provider (docs/spec/terraform-provider.md) against the
// integration stack: the provider in process (terraform-plugin-testing's ProtoV6ProviderFactories), driven by the pinned
// Terraform CLI, against a replica of the role api started through the production composition root (test/integration/testenv),
// with real tokens through the real authentication stage. Each test creates a database of its own; no artifact is stored.
//
// The CLI is .bin/terraform-<TERRAFORM_VERSION> of tools/versions.env (make terraform); TF_ACC_TERRAFORM_PATH names another,
// OpenTofu's for example (make tofu, with TF_ACC_PROVIDER_HOST=registry.opentofu.org).
package tfprovider

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) {
	if err := cli(); err != nil {
		fmt.Fprintln(os.Stderr, "tfprovider:", err)
		os.Exit(1)
	}
	os.Exit(testenv.Main(m))
}

// cli sets the environment terraform-plugin-testing reads: TF_ACC, without which it skips every test; the CLI's path, so it
// never downloads one; and no call to HashiCorp's update check.
func cli() error {
	for k, v := range map[string]string{"TF_ACC": "1", "CHECKPOINT_DISABLE": "1"} {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	bin := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if bin == "" {
		var err error
		if bin, err = pinnedTerraform(); err != nil {
			return err
		}
		if err := os.Setenv("TF_ACC_TERRAFORM_PATH", bin); err != nil {
			return err
		}
	}
	if st, err := os.Stat(bin); err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
		return fmt.Errorf("the CLI %s is not an executable file: run make terraform (or name one in TF_ACC_TERRAFORM_PATH)", bin)
	}
	return nil
}

// pinnedTerraform is .bin/terraform-<TERRAFORM_VERSION> of the checkout, the file make terraform writes.
func pinnedTerraform() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("the source path of the test is unknown")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..")
	f, err := os.Open(filepath.Join(root, "tools", "versions.env"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "TERRAFORM_VERSION="); ok {
			return filepath.Join(root, ".bin", "terraform-"+strings.TrimSpace(v)), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", errors.New("tools/versions.env pins no TERRAFORM_VERSION")
}
