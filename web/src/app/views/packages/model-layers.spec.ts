import { imageParts } from './image-facts';
import { configPaths, layerNames, layerRole } from './model-layers';

const D = (n: number): string => `sha256:${String(n).padStart(2, '0').repeat(32)}`;
const none = new Map<string, { path: string; cut: boolean }>();

describe("A model's files are named by their path or their role (formats/oci.md R-OCI-049)", () => {
  it('R-OCI-049 a layer that names its path is named by it, a cut one marked', () => {
    const names = layerNames(
      [
        { digest: D(1), mediaType: 'application/vnd.cncf.model.weight.v1.raw', path: 'SmolLM2-360M-Instruct-Q4_K_M.gguf' },
        { digest: D(2), mediaType: 'application/vnd.oci.image.layer.v1.tar', path: 'a/'.repeat(256), pathCut: true },
      ],
      none,
    );
    expect(names).toEqual([
      { text: 'SmolLM2-360M-Instruct-Q4_K_M.gguf', path: true, cut: false },
      { text: 'a/'.repeat(256), path: true, cut: true },
    ]);
  });

  it('R-OCI-049 a layer without a path is named by its role, a second of one role numbered, an unknown type not at all', () => {
    const names = layerNames(
      [
        { digest: D(1), mediaType: 'application/vnd.docker.ai.gguf.v3' },
        { digest: D(2), mediaType: 'application/vnd.docker.ai.gguf.v3' },
        { digest: D(3), mediaType: 'application/vnd.docker.ai.license' },
        { digest: D(4), mediaType: 'application/vnd.cnai.model.weight.config.v1.tar' },
        { digest: D(5), mediaType: 'application/vnd.kitops.modelkit.modelpart.v1.tar+zstd' },
        { digest: D(6), mediaType: 'application/vnd.oci.image.layer.v1.tar+gzip' },
      ],
      none,
    );
    expect(names.map((n) => n?.text ?? null)).toEqual([
      'Weights (GGUF)',
      'Weights (GGUF) 2',
      'License',
      'Weight configuration',
      'Model part',
      null,
    ]);
    expect(names.every((n) => n === null || !n.path)).toBe(true);
  });

  it("R-OCI-049 every role of the three packagings has its word", () => {
    const docker = ['gguf.v3', 'safetensors', 'dduf', 'license', 'mmproj', 'chat.template.jinja', 'model.file', 'vllm.config.tar', 'dir.tar'];
    expect(docker.map((t) => layerRole(`application/vnd.docker.ai.${t}`))).toEqual([
      'Weights (GGUF)',
      'Weights (safetensors)',
      'Weights (DDUF)',
      'License',
      'Multimodal projector',
      'Chat template',
      'Model file',
      'vLLM configuration',
      'Folder',
    ]);
    const modelPack = ['weight.v1.raw', 'weight.config.v1.tar', 'doc.v1.tar+gzip', 'code.v1.tar', 'dataset.v1.tar+zstd'];
    expect(modelPack.map((t) => layerRole(`application/vnd.cncf.model.${t}`))).toEqual([
      'Weights',
      'Weight configuration',
      'Documentation',
      'Code',
      'Dataset',
    ]);
    const kit = ['model', 'modelpart', 'dataset', 'code', 'docs', 'mcpb'];
    expect(kit.map((t) => layerRole(`application/vnd.kitops.modelkit.${t}.v1.tar`))).toEqual([
      'Model',
      'Model part',
      'Dataset',
      'Code',
      'Documentation',
      'MCP bundle',
    ]);
  });

  it("R-OCI-049 a KitOps layer is named by the path its config gives the layer's digest, for a reader who may read the config", () => {
    const blobs = {
      [D(9)]: {
        config: { digest: D(8), mediaType: 'application/vnd.kitops.modelkit.config.v1+json', size: 300 },
        layers: [
          { digest: D(1), mediaType: 'application/vnd.kitops.modelkit.model.v1.tar', size: 112 },
          { digest: D(3), mediaType: 'application/vnd.kitops.modelkit.docs.v1.tar', size: 20 },
        ],
      },
    };
    const configs = { [D(9)]: { kind: 'model', model: { packaging: 'kitops', files: [{ digest: D(1), path: 'model' }, { digest: D(3), path: 'README.md' }] } } };
    const reader = imageParts({ digest: D(9), kind: 'model', blobs, configs }, [])[0]!;
    expect(reader.layerNames.map((n) => n?.text)).toEqual(['model', 'README.md']);
    // A model's config is no image's configuration: the part has none to show (R-OCI-048).
    expect(reader.configuration).toBeNull();
    const noConfig = imageParts({ digest: D(9), kind: 'model', blobs }, [])[0]!;
    expect(noConfig.layerNames.map((n) => n?.text)).toEqual(['Model', 'Documentation']);
    expect(configPaths({ configs: { [D(9)]: { kind: 'model', model: { files: 'x' } } } }, D(9)).size).toBe(0);
  });
});
