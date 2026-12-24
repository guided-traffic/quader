# Builds the RubyGems testdata of internal/formats/rubygems with gem build and Ruby's Marshal.
# Run in the official ruby image, see the README beside the files.
require "rubygems/package"
require "zlib"
require "fileutils"
require "tmpdir"

out = ARGV.fetch(0)
FileUtils.mkdir_p(out)
work = Dir.mktmpdir("gems")

def gemspec(dir, body)
  File.write(File.join(dir, "g.gemspec"), body)
end

specs = {
  "quaderdemo-0.1.0" => <<~RUBY,
    Gem::Specification.new do |s|
      s.name = "quaderdemo"
      s.version = "0.1.0"
      s.summary = "A gem of one line for Quader's tests"
      s.description = "Prints a greeting.\nIts second line says: nothing more."
      s.authors = ["Quader Test", "Second Author"]
      s.email = ["dev@example.com"]
      s.homepage = "https://example.com/quaderdemo"
      s.license = "MIT"
      s.files = ["lib/quaderdemo.rb"]
      s.required_ruby_version = ">= 3.2"
      s.metadata = { "source_code_uri" => "https://example.com/quaderdemo/src", "rubygems_mfa_required" => "true" }
      s.add_dependency "rack", "~> 3.0"
      s.add_dependency "json", ">= 2.0", "< 3"
      s.add_development_dependency "rake"
    end
  RUBY
  "quaderdemo-0.2.0.rc1-x86_64-linux" => <<~RUBY,
    Gem::Specification.new do |s|
      s.name = "quaderdemo"
      s.version = "0.2.0.rc1"
      s.platform = "x86_64-linux"
      s.summary = "A platform gem of one line"
      s.authors = ["Quader Test"]
      s.email = "dev@example.com"
      s.files = ["lib/quaderdemo.rb"]
      s.add_dependency "quaderdemo-core", "= 0.2.0.rc1"
    end
  RUBY
  "Acme_Tools-1.0" => <<~RUBY,
    Gem::Specification.new do |s|
      s.name = "Acme_Tools"
      s.version = "1.0"
      s.summary = "Signed, with a dependency on quaderdemo 0.1.0"
      s.authors = ["Quader Test"]
      s.files = ["lib/quaderdemo.rb"]
      s.licenses = ["MIT", "Apache-2.0"]
      s.add_dependency "quaderdemo", "= 0.1.0"
      s.add_dependency "quaderdemo-core", "~> 1.0", "!= 1.0.3"
      s.signing_key = "#{ENV.fetch("GEM_KEY")}"
      s.cert_chain = ["#{ENV.fetch("GEM_CERT")}"]
    end
  RUBY
  "quaderdemo-0.3.0" => <<~RUBY,
    Gem::Specification.new do |s|
      s.name = "quaderdemo"
      s.version = "0.3.0"
      s.summary = "A gem whose first author has no address"
      s.authors = ["Quader Test", "Second Author"]
      s.email = [nil, "dev@example.com"]
      s.files = ["lib/quaderdemo.rb"]
    end
  RUBY
}

built = []
specs.each do |full, body|
  dir = File.join(work, full)
  FileUtils.mkdir_p(File.join(dir, "lib"))
  File.write(File.join(dir, "lib/quaderdemo.rb"), "puts 'Hello from Quader'\n")
  gemspec(dir, body)
  Dir.chdir(dir) { system("gem", "build", "g.gemspec", "--output", File.join(out, "#{full}.gem"), exception: true) }
  built << File.join(out, "#{full}.gem")
end

# The .rz of each gem as rubygems.org and the indexer write it: Marshal.dump of the specification read from the .gem, deflated.
loaded = built.map { |path| Gem::Package.new(path).spec }
loaded.each do |spec|
  File.binwrite(File.join(out, "#{spec.full_name}.gemspec.marshal"), Marshal.dump(spec))
  File.binwrite(File.join(out, "#{spec.full_name}.gemspec.rz"), Zlib::Deflate.deflate(Marshal.dump(spec)))
end

# The three specs files as the indexer writes them (Gem::Indexer#build_modern_index and #compact_specs).
def compact(specs)
  names, versions, platforms = {}, {}, {}
  specs.map do |name, version, platform|
    names[name] = name unless names.include?(name)
    versions[version] = version unless versions.include?(version)
    platforms[platform] = platform unless platforms.include?(platform)
    [names[name], versions[version], platforms[platform]]
  end
end
tuple = ->(s) { p = s.original_platform; p = Gem::Platform::RUBY if p.nil? || p.empty?; [s.name, s.version, p] }
indexed = loaded.reject { |s| s.full_name == "quaderdemo-0.3.0" } # for its .rz alone
all = indexed.sort_by { |s| [s.name, s.version, s.original_platform.to_s] }
release = all.reject { |s| s.version.prerelease? }
pre = all.select { |s| s.version.prerelease? }
latest = release.group_by { |s| [s.name, s.original_platform] }.map { |_, v| v.max_by(&:version) }
{ "specs.4.8" => release, "latest_specs.4.8" => latest, "prerelease_specs.4.8" => pre }.each do |name, list|
  data = Marshal.dump(compact(list.map(&tuple)))
  File.binwrite(File.join(out, "#{name}"), data)
  Zlib::GzipWriter.open(File.join(out, "#{name}.gz")) { |gz| gz.mtime = 0; gz.write(data) }
end

# A gem signed as RubyGems before 2.7 signed: its writer and signer are those of today with the digest of then, DIGEST_NAME "SHA1", so every
# <entry>.sig is OpenSSL::PKey#sign with SHA-1 of the entry's SHA-1 digest and checksums.yaml.gz names SHA1 and SHA512.
dir = File.join(work, "quaderdemo-0.4.0")
FileUtils.mkdir_p(File.join(dir, "lib"))
File.write(File.join(dir, "lib/quaderdemo.rb"), "puts 'Hello from Quader'\n")
gemspec(dir, <<~RUBY)
  Gem::Specification.new do |s|
    s.name = "quaderdemo"
    s.version = "0.4.0"
    s.summary = "Signed over SHA-1"
    s.authors = ["Quader Test"]
    s.email = "dev@example.com"
    s.files = ["lib/quaderdemo.rb"]
    s.licenses = ["MIT"]
    s.signing_key = "#{ENV.fetch("GEM_KEY")}"
    s.cert_chain = ["#{ENV.fetch("GEM_CERT")}"]
  end
RUBY
Gem::Security.send(:remove_const, :DIGEST_NAME)
Gem::Security.const_set(:DIGEST_NAME, "SHA1")
Dir.chdir(dir) { Gem::Package.build(Gem::Specification.load("g.gemspec"), false, false, File.join(out, "quaderdemo-0.4.0.gem")) }
