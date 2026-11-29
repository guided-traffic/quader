import { zipArchive } from './advisories';

/**
 * The NuGet package the walk of `repository-nuget-upload` pushes through the screen's dialog (R-NUGET-006), and the seed pushes first
 * through the same routes with the same bytes. The package then exists from the start of every run: the walk's push is a replay, and no
 * screen of a run adds a package the screens after it count or list (the Bastion's packages, the malware scan's waiting artifacts). Before
 * the seed pushed it, a fresh instance had it only once the walk had run, and every later run on the instance had it from the start.
 */
export const screenUpload = { id: 'Acme.Platform.ScreenUpload', version: '1.0.0' } as const;

const nuspec = (types: string): Buffer =>
  Buffer.from(
    `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>${screenUpload.id}</id><version>${screenUpload.version}</version><authors>Platform engineering</authors><description>Uploaded on the screen.</description>${types}</metadata></package>`,
  );

/** The `.nupkg`: the nuspec and one library. */
export function screenUploadPackage(): Buffer {
  const id = screenUpload.id;
  return zipArchive([{ name: `${id}.nuspec`, data: nuspec('') }, { name: `lib/net8.0/${id}.dll`, data: Buffer.from('MZ screen upload') }]);
}

/** The `.snupkg`: the nuspec as a symbol package and one `.pdb`. */
export function screenUploadSymbols(): Buffer {
  const id = screenUpload.id;
  return zipArchive([
    { name: `${id}.nuspec`, data: nuspec('<packageTypes><packageType name="SymbolsPackage" /></packageTypes>') },
    { name: `lib/net8.0/${id}.pdb`, data: Buffer.concat([Buffer.from('BSJB'), Buffer.alloc(60)]) },
  ]);
}
