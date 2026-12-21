// Package all imports and registers every format (R-ARCH-010). The composition
// root imports it for its effect.
package all

// The texts of every format's settings schema as units of the web's translation (R-UI-088).
//go:generate go run ../../tools/settingtexts -out ../../../web/src/app/features/repositories/setting-texts.generated.ts

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/internal/formats/apk"
	"github.com/guided-traffic/quader/internal/formats/cargo"
	"github.com/guided-traffic/quader/internal/formats/clamav"
	"github.com/guided-traffic/quader/internal/formats/composer"
	"github.com/guided-traffic/quader/internal/formats/conan"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/formats/cran"
	"github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/generic"
	gomod "github.com/guided-traffic/quader/internal/formats/go"
	"github.com/guided-traffic/quader/internal/formats/helm"
	"github.com/guided-traffic/quader/internal/formats/hex"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/formats/maven"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/formats/pub"
	"github.com/guided-traffic/quader/internal/formats/pypi"
	"github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/formats/rubygems"
	"github.com/guided-traffic/quader/internal/formats/terraform"
	"github.com/guided-traffic/quader/internal/formats/vsx"
)

func init() {
	formats.Register(generic.Format{})
	formats.Register(npm.New())
	formats.Register(nuget.New())
	formats.Register(oci.New())
	formats.Register(deb.New())
	formats.Register(ansible.New())
	formats.Register(clamav.Format{})
	formats.Register(terraform.Format{})
	formats.Register(huggingface.New())
	formats.Register(ollama.New())
	formats.Register(pypi.New())
	formats.Register(helm.New())
	formats.Register(gomod.New())
	formats.Register(maven.New())
	formats.Register(apk.New())
	formats.Register(conda.New())
	formats.Register(rpm.New())
	formats.Register(cargo.New())
	formats.Register(composer.New())
	formats.Register(rubygems.New())
	formats.Register(pub.New())
	formats.Register(conan.New())
	formats.Register(cran.New())
	formats.Register(vsx.New())
	formats.Register(hex.New())
}
