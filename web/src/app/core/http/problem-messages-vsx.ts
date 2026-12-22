/**
 * The codes a publish of a VS Code extension is refused with (formats/vsx.md R-VSX-028, R-VSX-032): what the dialog Upload extension says in
 * the reader's language, with what helps; the notice keeps the server's own sentence, which names what was refused, among its facts
 * (R-UI-216).
 */
export function describeVsxProblem(code: string | null): string | null {
  switch (code) {
    case 'vsx_invalid_package':
      return $localize`:@@problem.vsx_invalid_package:This file is not a .vsix Quader can publish. The server's message says what is wrong with it; package the extension again and upload the new file.`;
    case 'vsx_invalid_version':
      return $localize`:@@problem.vsx_invalid_version:The version in the extension's package.json is not a version number an extension can have, such as 1.4.0. Correct it, package the extension again and upload the new file.`;
    case 'vsx_invalid_name':
      return $localize`:@@problem.vsx_invalid_name:The publisher or the name in the extension's package.json holds characters an extension ID cannot have. Correct it, package the extension again and upload the new file.`;
    case 'vsx_invalid_platform':
      return $localize`:@@problem.vsx_invalid_platform:The extension is packaged for a target platform extension registries do not know. Package it again for one they know, such as linux-x64, or for every platform.`;
    case 'vsx_version_exists':
      return $localize`:@@problem.vsx_version_exists:This version is already published for this platform with other content, or it lies in the trash. A published version never changes: raise the version in package.json, package the extension again and upload the new file.`;
    case 'no_deploy_target':
      return $localize`:@@problem.no_deploy_target:This virtual repository has no deployment target, so it cannot store an upload. Upload to a local repository, or ask someone who manages this one to choose a deployment target.`;
    default:
      return null;
  }
}
