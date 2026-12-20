# -*- coding: utf-8 -*-
import os
from conan import ConanFile
from conan.tools.files import load

required_conan_version = ">=2.0"


def _helper(conanfile):
    conanfile.requires(f"helper/{conanfile.version}")


class _Base(ConanFile):
    name = "not-the-recipe"


class AcmeConan(ConanFile):
    """The recipe's docstring; name = "not an attribute"."""
    name = "acme"
    version = '1.0.0'
    license = "MIT", 'BSD-3-Clause'
    author = r"Acme \ Builders"
    url = R"https://example.com/acme"
    homepage = f"https://example.com/{{acme}}"
    description = ("A library "  # a comment between the parts
                   'of ''tiny '
                   """things""" \
                   u" (é\u00e9\x41)")
    topics = ["acme", "tiny"]
    topics += ("more",)
    package_type = "librar" \
        "y"
    settings = "os"
    options = {"shared": [True, False], "level": [1, -2, None, "ANY"],
               'with_zlib': (True, False)}
    default_options = {"shared": False, "level": -2, "*:shared": True,
                       "with_zlib": True}
    deprecated = "acme-ng"
    requires = "zlib/[>=1.2.11 <2]", "openssl/3.0.0"
    tool_requires = "cmake/[>=3.20]"
    test_requires = ["gtest/1.14.0"]
    build_requires = load(os.path.join("x", "y"))
	
    if os.name == "nt":
        settings = "os", "arch"

    def requirements(self):
        self.requires("fmt/10.2.1", transitive_headers=True)
        self.requires("spdlog/" "1.14.1")
        if self.options.with_zlib:
            self.requires("zlib/[>=1.2.11 <2]")
        else:
            self.requires("zlib/1.3.1")
        self.requires(f"boost/{self.version}")
        self.requires(self.dependency_ref)
        self.requires(None)
        self.requires(b"bytes/1.0")
        self.requires("{}/1.0".format("name"))
        x = f"{self.name!r:>{10}} {'nested'} {"quoted"}"
        self.requires(ref="keyword/1.0")

    def build_requirements(self):
        self.tool_requires("ninja/1.12.1")
        self.test_requires("catch2/3.5.0", force=True)
        self.build_requires("make/4.4")

    def package_info(self):
        name = "assigned-in-a-method"


class Second(ConanFile):
    name = "second"


version = "module-level"
