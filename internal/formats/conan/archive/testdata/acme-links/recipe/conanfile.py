import os

from conan import ConanFile
from conan.tools.files import copy


class AcmeLinksConan(ConanFile):
    name = "acme-links"
    version = "1.0.0"
    license = "MIT"
    description = "A header-only package with links"
    settings = "os", "arch", "build_type"
    options = {"shared": [True, False]}
    default_options = {"shared": False}
    exports = "notes.txt"
    exports_sources = "include/*"
    no_copy_source = True

    def requirements(self):
        self.requires("tiny/[>=1.0 <2]")

    def package(self):
        copy(self, "*", os.path.join(self.source_folder, "include"), os.path.join(self.package_folder, "include"))
        os.symlink("acme.h", os.path.join(self.package_folder, "include", "alias.h"))
        os.symlink("include", os.path.join(self.package_folder, "inc"))
        os.makedirs(os.path.join(self.package_folder, "share", "empty"))
