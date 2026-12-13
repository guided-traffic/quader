import { GuideSection } from '../../api/guides-api';

/**
 * The heading of each section of a format's guide in the reader's language (R-UI-049, Q-UI-86 as amended on 2026-11-27): the heading is
 * the page's frame, the text under it stays the format's English. One unit per section, keyed by the section's stable ID, as
 * `FORMAT_CLIENTS` is the table of the clients' names; the English is the server's `title` word for word. A format's section that is
 * not in this table fails `TestR_UI_049_EveryGuideHeadingHasAUnitInBothLanguages` (internal/formats/all), which reads this file:
 * every entry is `'<id>': $localize\`:@@guide.title.<id>:<the section's title>\``, one per line. A function, not a constant, so that
 * a test that loads the German translations reads them.
 */
function guideTitles(): Readonly<Record<string, string>> {
  return {
    // ansible
    'ansible.local.what': $localize`:@@guide.title.ansible.local.what:What a local repository is`,
    'ansible.remote.what': $localize`:@@guide.title.ansible.remote.what:What a remote repository is`,
    'ansible.virtual.what': $localize`:@@guide.title.ansible.virtual.what:What a virtual repository is`,
    'ansible.configure': $localize`:@@guide.title.ansible.configure:Point ansible-galaxy at the repository`,
    'ansible.authenticate': $localize`:@@guide.title.ansible.authenticate:Which credential ansible-galaxy sends`,
    'ansible.install': $localize`:@@guide.title.ansible.install:Install collections and roles`,
    'ansible.publish': $localize`:@@guide.title.ansible.publish:Publish a collection`,
    'ansible.maintain': $localize`:@@guide.title.ansible.maintain:Remove a version, import tasks and tombstones`,
    'ansible.troubleshooting': $localize`:@@guide.title.ansible.troubleshooting:Troubleshooting`,
    // clamav
    'clamav.what': $localize`:@@guide.title.clamav.what:What this repository is`,
    'clamav.configure': $localize`:@@guide.title.clamav.configure:Point freshclam at Quader`,
    'clamav.authenticate': $localize`:@@guide.title.clamav.authenticate:Sign freshclam in`,
    'clamav.install': $localize`:@@guide.title.clamav.install:Run freshclam`,
    'clamav.troubleshooting': $localize`:@@guide.title.clamav.troubleshooting:Troubleshooting`,
    // deb
    'deb.local.what': $localize`:@@guide.title.deb.local.what:What a local repository is`,
    'deb.remote.what': $localize`:@@guide.title.deb.remote.what:What a remote repository is`,
    'deb.virtual.what': $localize`:@@guide.title.deb.virtual.what:What a virtual repository is`,
    'deb.configure': $localize`:@@guide.title.deb.configure:Add the repository as a source`,
    'deb.remote.keys': $localize`:@@guide.title.deb.remote.keys:Which key the client trusts`,
    'deb.authenticate': $localize`:@@guide.title.deb.authenticate:Which credential APT sends`,
    'deb.install': $localize`:@@guide.title.deb.install:Install a package`,
    'deb.publish': $localize`:@@guide.title.deb.publish:Upload a package`,
    'deb.maintain': $localize`:@@guide.title.deb.maintain:Move, delete and re-sign`,
    'deb.virtual.maintain': $localize`:@@guide.title.deb.virtual.maintain:Members and what a build says about them`,
    'deb.troubleshooting': $localize`:@@guide.title.deb.troubleshooting:Troubleshooting`,
    // generic
    'generic.local.what': $localize`:@@guide.title.generic.local.what:What a generic local repository is`,
    'generic.remote.what': $localize`:@@guide.title.generic.remote.what:What a generic remote repository is`,
    'generic.virtual.what': $localize`:@@guide.title.generic.virtual.what:What a generic virtual repository is`,
    'generic.configure': $localize`:@@guide.title.generic.configure:Point curl at the repository`,
    'generic.wget.configure': $localize`:@@guide.title.generic.wget.configure:Point wget at the repository`,
    'generic.powershell.configure': $localize`:@@guide.title.generic.powershell.configure:Point PowerShell at the repository`,
    'generic.authenticate': $localize`:@@guide.title.generic.authenticate:Sign curl in`,
    'generic.wget.authenticate': $localize`:@@guide.title.generic.wget.authenticate:Sign wget in`,
    'generic.powershell.authenticate': $localize`:@@guide.title.generic.powershell.authenticate:Sign PowerShell in`,
    'generic.install': $localize`:@@guide.title.generic.install:Download files`,
    'generic.wget.install': $localize`:@@guide.title.generic.wget.install:Download files`,
    'generic.powershell.install': $localize`:@@guide.title.generic.powershell.install:Download files`,
    'generic.virtual.publish': $localize`:@@guide.title.generic.virtual.publish:Upload through the virtual repository`,
    'generic.publish': $localize`:@@guide.title.generic.publish:Upload files`,
    'generic.wget.publish': $localize`:@@guide.title.generic.wget.publish:Upload files`,
    'generic.powershell.publish': $localize`:@@guide.title.generic.powershell.publish:Upload files`,
    'generic.maintain': $localize`:@@guide.title.generic.maintain:Replace and delete files`,
    'generic.wget.maintain': $localize`:@@guide.title.generic.wget.maintain:Replace and delete files`,
    'generic.powershell.maintain': $localize`:@@guide.title.generic.powershell.maintain:Replace and delete files`,
    'generic.endpoint': $localize`:@@guide.title.generic.endpoint:On this endpoint`,
    'generic.troubleshooting': $localize`:@@guide.title.generic.troubleshooting:Troubleshooting`,
    // npm
    'npm.local.what': $localize`:@@guide.title.npm.local.what:What a local repository is`,
    'npm.remote.what': $localize`:@@guide.title.npm.remote.what:What a remote repository is`,
    'npm.virtual.what': $localize`:@@guide.title.npm.virtual.what:What a virtual repository is`,
    'npm.configure': $localize`:@@guide.title.npm.configure:Point the client at the repository`,
    'npm.authenticate': $localize`:@@guide.title.npm.authenticate:Sign the client in`,
    'npm.install': $localize`:@@guide.title.npm.install:Install packages`,
    'npm.publish': $localize`:@@guide.title.npm.publish:Publish a package`,
    'npm.maintain': $localize`:@@guide.title.npm.maintain:Dist-tags and unpublish`,
    'npm.audit': $localize`:@@guide.title.npm.audit:Security audit`,
    'npm.lockfiles': $localize`:@@guide.title.npm.lockfiles:Lockfiles`,
    'npm.endpoint': $localize`:@@guide.title.npm.endpoint:On this endpoint`,
    'npm.troubleshooting': $localize`:@@guide.title.npm.troubleshooting:Troubleshooting`,
    // nuget
    'nuget.local.what': $localize`:@@guide.title.nuget.local.what:What a local repository is`,
    'nuget.remote.what': $localize`:@@guide.title.nuget.remote.what:What a remote repository is`,
    'nuget.virtual.what': $localize`:@@guide.title.nuget.virtual.what:What a virtual repository is`,
    'nuget.configure': $localize`:@@guide.title.nuget.configure:Point the client at the repository`,
    'nuget.authenticate': $localize`:@@guide.title.nuget.authenticate:Sign the client in`,
    'nuget.install': $localize`:@@guide.title.nuget.install:Restore and install packages`,
    'nuget.publish': $localize`:@@guide.title.nuget.publish:Push a package`,
    'nuget.maintain': $localize`:@@guide.title.nuget.maintain:Unlist, relist and delete`,
    'nuget.lockfiles': $localize`:@@guide.title.nuget.lockfiles:Lock files`,
    'nuget.endpoint': $localize`:@@guide.title.nuget.endpoint:On this endpoint`,
    'nuget.troubleshooting': $localize`:@@guide.title.nuget.troubleshooting:Troubleshooting`,
    // oci
    'oci.local.what': $localize`:@@guide.title.oci.local.what:What a local repository is`,
    'oci.remote.what': $localize`:@@guide.title.oci.remote.what:What a remote repository is`,
    'oci.virtual.what': $localize`:@@guide.title.oci.virtual.what:What a virtual repository is`,
    'oci.models': $localize`:@@guide.title.oci.models:Models`,
    'oci.wasm': $localize`:@@guide.title.oci.wasm:WebAssembly`,
    'oci.configure': $localize`:@@guide.title.oci.configure:Sign the client in`,
    'oci.models.configure': $localize`:@@guide.title.oci.models.configure:Sign the client in`,
    'oci.wasm.configure': $localize`:@@guide.title.oci.wasm.configure:Sign the client in`,
    'oci.authenticate': $localize`:@@guide.title.oci.authenticate:Which credential the client sends`,
    'oci.install': $localize`:@@guide.title.oci.install:Pull an image`,
    'oci.helm.install': $localize`:@@guide.title.oci.helm.install:Pull a chart`,
    'oci.models.install': $localize`:@@guide.title.oci.models.install:Pull a model`,
    'oci.wasm.install': $localize`:@@guide.title.oci.wasm.install:Pull a component`,
    'oci.build-caches': $localize`:@@guide.title.oci.build-caches:Build caches`,
    'oci.publish': $localize`:@@guide.title.oci.publish:Push an image`,
    'oci.helm.publish': $localize`:@@guide.title.oci.helm.publish:Push a chart`,
    'oci.models.publish': $localize`:@@guide.title.oci.models.publish:Push a model`,
    'oci.wasm.publish': $localize`:@@guide.title.oci.wasm.publish:Push a component`,
    'oci.promote': $localize`:@@guide.title.oci.promote:Promote an image`,
    'oci.set-back': $localize`:@@guide.title.oci.set-back:Set a tag back`,
    'oci.maintain': $localize`:@@guide.title.oci.maintain:Delete tags, images and layers`,
    'oci.endpoint': $localize`:@@guide.title.oci.endpoint:On this endpoint`,
    'oci.troubleshooting': $localize`:@@guide.title.oci.troubleshooting:Troubleshooting`,
    // terraform
    'terraform.what': $localize`:@@guide.title.terraform.what:What this repository is`,
    'terraform.configure': $localize`:@@guide.title.terraform.configure:Name the registry's host in an address`,
    'terraform.authenticate': $localize`:@@guide.title.terraform.authenticate:Give Terraform a token`,
    'terraform.authenticate-tofu': $localize`:@@guide.title.terraform.authenticate-tofu:Give OpenTofu a token`,
    'terraform.install': $localize`:@@guide.title.terraform.install:Install a module or a provider`,
    'terraform.publish': $localize`:@@guide.title.terraform.publish:Publish a module or a provider`,
    'terraform.troubleshooting': $localize`:@@guide.title.terraform.troubleshooting:Troubleshooting`,
    'terraform.remote.what': $localize`:@@guide.title.terraform.remote.what:What a remote repository is`,
    'terraform.virtual.what': $localize`:@@guide.title.terraform.virtual.what:What a virtual repository is`,
    'terraform.remote.configure': $localize`:@@guide.title.terraform.remote.configure:Point the clients at the mirror`,
    'terraform.remote.authenticate': $localize`:@@guide.title.terraform.remote.authenticate:Give the client a token`,
    'terraform.remote.install': $localize`:@@guide.title.terraform.remote.install:Install a provider`,
    'terraform.remote.troubleshooting': $localize`:@@guide.title.terraform.remote.troubleshooting:Troubleshooting`,
    // huggingface
    'huggingface.what': $localize`:@@guide.title.huggingface.what:What this repository is`,
    'huggingface.configure': $localize`:@@guide.title.huggingface.configure:Point the clients at Quader`,
    'huggingface.authenticate': $localize`:@@guide.title.huggingface.authenticate:Sign the clients in`,
    'huggingface.install': $localize`:@@guide.title.huggingface.install:Download a model`,
    'huggingface.troubleshooting': $localize`:@@guide.title.huggingface.troubleshooting:Troubleshooting`,
    // ollama
    'ollama.what': $localize`:@@guide.title.ollama.what:What this repository is`,
    'ollama.configure': $localize`:@@guide.title.ollama.configure:Name the registry's host in a model's name`,
    'ollama.authenticate': $localize`:@@guide.title.ollama.authenticate:Register the Ollama server's key`,
    'ollama.install': $localize`:@@guide.title.ollama.install:Pull a model`,
    'ollama.publish': $localize`:@@guide.title.ollama.publish:Push a model`,
    'ollama.troubleshooting': $localize`:@@guide.title.ollama.troubleshooting:Troubleshooting`,
    // pypi
    'pypi.local.what': $localize`:@@guide.title.pypi.local.what:What a local repository is`,
    'pypi.remote.what': $localize`:@@guide.title.pypi.remote.what:What a remote repository is`,
    'pypi.virtual.what': $localize`:@@guide.title.pypi.virtual.what:What a virtual repository is`,
    'pypi.configure': $localize`:@@guide.title.pypi.configure:Point the client at the index`,
    'pypi.authenticate': $localize`:@@guide.title.pypi.authenticate:Where the client keeps the token`,
    'pypi.install': $localize`:@@guide.title.pypi.install:Install packages`,
    'pypi.publish': $localize`:@@guide.title.pypi.publish:Publish a package`,
    'pypi.maintain': $localize`:@@guide.title.pypi.maintain:Yank and delete`,
    'pypi.lockfiles': $localize`:@@guide.title.pypi.lockfiles:Lock files and hashes`,
    'pypi.troubleshooting': $localize`:@@guide.title.pypi.troubleshooting:Troubleshooting`,
    // helm
    'helm.local.what': $localize`:@@guide.title.helm.local.what:What a local repository is`,
    'helm.remote.what': $localize`:@@guide.title.helm.remote.what:What a remote repository is`,
    'helm.virtual.what': $localize`:@@guide.title.helm.virtual.what:What a virtual repository is`,
    'helm.configure': $localize`:@@guide.title.helm.configure:Add the repository`,
    'helm.authenticate': $localize`:@@guide.title.helm.authenticate:Where the client keeps the token`,
    'helm.install': $localize`:@@guide.title.helm.install:Install charts`,
    'helm.publish': $localize`:@@guide.title.helm.publish:Publish a chart`,
    'helm.maintain': $localize`:@@guide.title.helm.maintain:Deprecate and delete`,
    'helm.troubleshooting': $localize`:@@guide.title.helm.troubleshooting:Troubleshooting`,
    // go
    'go.local.what': $localize`:@@guide.title.go.local.what:What a local repository is`,
    'go.remote.what': $localize`:@@guide.title.go.remote.what:What a remote repository is`,
    'go.virtual.what': $localize`:@@guide.title.go.virtual.what:What a virtual repository is`,
    'go.configure': $localize`:@@guide.title.go.configure:Point the go command at the repository`,
    'go.authenticate': $localize`:@@guide.title.go.authenticate:Where the go command reads the token`,
    'go.install': $localize`:@@guide.title.go.install:Add modules`,
    'go.publish': $localize`:@@guide.title.go.publish:Publish a module version`,
    'go.maintain': $localize`:@@guide.title.go.maintain:Retract, deprecate and delete`,
    'go.troubleshooting': $localize`:@@guide.title.go.troubleshooting:Troubleshooting`,
  };
}

/**
 * A section's heading in the reader's language, and whether it is the server's English: a section this table does not know (only a
 * test format's, as the Go test holds every registered one) keeps the server's `title`, marked English by the caller.
 */
export function guideTitle(section: Pick<GuideSection, 'id' | 'title'>): { readonly text: string; readonly english: boolean } {
  const text = guideTitles()[section.id];
  return text === undefined ? { text: section.title, english: true } : { text, english: false };
}
