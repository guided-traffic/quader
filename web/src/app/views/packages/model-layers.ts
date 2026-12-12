/*
 * The names of a model's files in the tab Files (formats/oci.md R-OCI-049, Q-OCI-302): a layer is named by the path it names (its
 * annotation, kept as the layer's `path`, or the path a KitOps config gives the layer's digest), else by the role its media type says
 * ("Weights (GGUF)", "License"), a second layer of one role numbered ("Weights 2"). A layer of neither stays "Layer 3" as an image's. Its
 * digest is never its name (R-UI-283): it opens from the row's checksums button. Pure functions, so the rules are tested without a screen.
 */

/** What names a layer: its media type and the path its annotations name. */
export interface NamedLayer {
  readonly digest: string;
  readonly mediaType: string;
  readonly path?: string;
  readonly pathCut?: boolean;
}

/** A layer's name: a path (written as code, never translated), or a role in the reader's words; `cut` marks a path cut at its bound. */
export interface LayerName {
  readonly text: string;
  readonly path: boolean;
  readonly cut: boolean;
}

const DOCKER = 'application/vnd.docker.ai.';
const MODELPACK = /^application\/vnd\.(?:cncf|cnai)\.model\.([a-z.]+?)\.v1\./;
const KITOPS = /^application\/vnd\.kitops\.modelkit\.([a-z]+)\.v1\./;

function dockerRole(rest: string): string | null {
  if (rest.startsWith('gguf')) return $localize`:@@pkg.model.role.gguf:Weights (GGUF)`;
  if (rest.startsWith('safetensors')) return $localize`:@@pkg.model.role.safetensors:Weights (safetensors)`;
  if (rest.startsWith('dduf')) return $localize`:@@pkg.model.role.dduf:Weights (DDUF)`;
  if (rest.startsWith('license')) return $localize`:@@pkg.model.role.license:License`;
  if (rest.startsWith('mmproj')) return $localize`:@@pkg.model.role.mmproj:Multimodal projector`;
  if (rest.startsWith('chat.template')) return $localize`:@@pkg.model.role.chat-template:Chat template`;
  if (rest.startsWith('model.file')) return $localize`:@@pkg.model.role.model-file:Model file`;
  if (rest.startsWith('vllm.config')) return $localize`:@@pkg.model.role.vllm:vLLM configuration`;
  if (rest.startsWith('dir.')) return $localize`:@@pkg.model.role.folder:Folder`;
  return null;
}

function modelPackRole(kind: string): string | null {
  switch (kind) {
    case 'weight':
      return $localize`:@@pkg.model.role.weights:Weights`;
    case 'weight.config':
      return $localize`:@@pkg.model.role.weight-config:Weight configuration`;
    case 'doc':
      return $localize`:@@pkg.model.role.documentation:Documentation`;
    case 'code':
      return $localize`:@@pkg.model.role.code:Code`;
    case 'dataset':
      return $localize`:@@pkg.model.role.dataset:Dataset`;
  }
  return null;
}

function kitRole(kind: string): string | null {
  switch (kind) {
    case 'model':
      return $localize`:@@pkg.model.role.model:Model`;
    case 'modelpart':
      return $localize`:@@pkg.model.role.model-part:Model part`;
    case 'dataset':
      return $localize`:@@pkg.model.role.dataset:Dataset`;
    case 'code':
      return $localize`:@@pkg.model.role.code:Code`;
    case 'docs':
      return $localize`:@@pkg.model.role.documentation:Documentation`;
    case 'mcpb':
      return $localize`:@@pkg.model.role.mcp:MCP bundle`;
  }
  return null;
}

/** An Ollama model's layers (formats/ollama.md R-OLL-004, R-OLL-018): `application/vnd.ollama.image.<role>`. */
const OLLAMA = 'application/vnd.ollama.image.';

function ollamaRole(role: string): string | null {
  switch (role) {
    case 'model':
      return $localize`:@@pkg.model.role.gguf:Weights (GGUF)`;
    case 'tensor':
      return $localize`:@@pkg.model.role.tensor:Tensor`;
    case 'projector':
      return $localize`:@@pkg.model.role.mmproj:Multimodal projector`;
    case 'adapter':
      return $localize`:@@pkg.model.role.adapter:Adapter`;
    case 'embed':
      return $localize`:@@pkg.model.role.embed:Embedding model`;
    case 'draft':
      return $localize`:@@pkg.model.role.draft:Draft model`;
    case 'template':
    case 'prompt':
      return $localize`:@@pkg.model.role.chat-template:Chat template`;
    case 'system':
      return $localize`:@@pkg.model.role.system:System prompt`;
    case 'params':
      return $localize`:@@pkg.model.role.params:Parameters`;
    case 'messages':
      return $localize`:@@pkg.model.role.messages:Messages`;
    case 'license':
      return $localize`:@@pkg.model.role.license:License`;
  }
  return null;
}

/** The role a model's layer plays by its media type; null for a type no model packaging names. */
export function layerRole(mediaType: string): string | null {
  const t = mediaType.toLowerCase();
  if (t.startsWith(OLLAMA)) return ollamaRole(t.slice(OLLAMA.length));
  if (t.startsWith(DOCKER)) return dockerRole(t.slice(DOCKER.length));
  const mp = MODELPACK.exec(t);
  if (mp) return modelPackRole(mp[1]!);
  const kit = KITOPS.exec(t);
  return kit ? kitRole(kit[1]!) : null;
}

/**
 * The paths a KitOps config names for its layers, by digest (`metadata.configs[<manifest>].model.files`); empty for a reader who may not
 * read the config, whose layers are then named by their roles.
 */
export function configPaths(metadata: Readonly<Record<string, unknown>>, manifest: string): ReadonlyMap<string, { path: string; cut: boolean }> {
  const configs = metadata['configs'];
  const out = new Map<string, { path: string; cut: boolean }>();
  if (typeof configs !== 'object' || configs === null) return out;
  const cfg = (configs as Record<string, unknown>)[manifest];
  const model = typeof cfg === 'object' && cfg !== null ? (cfg as Record<string, unknown>)['model'] : undefined;
  const files = typeof model === 'object' && model !== null ? (model as Record<string, unknown>)['files'] : undefined;
  if (!Array.isArray(files)) return out;
  for (const f of files as unknown[]) {
    if (typeof f !== 'object' || f === null) continue;
    const r = f as Record<string, unknown>;
    if (typeof r['digest'] === 'string' && typeof r['path'] === 'string' && r['path'] !== '' && !out.has(r['digest'])) {
      out.set(r['digest'], { path: r['path'], cut: r['cut'] === true });
    }
  }
  return out;
}

/**
 * The names of a manifest's layers in their order: each by its path, else by its role (numbered from the second of a role on), else
 * null, which the page writes as "Layer n".
 */
export function layerNames(layers: readonly NamedLayer[], paths: ReadonlyMap<string, { path: string; cut: boolean }>): (LayerName | null)[] {
  const seen = new Map<string, number>();
  return layers.map((l): LayerName | null => {
    const own = l.path ?? '';
    if (own !== '') return { text: own, path: true, cut: l.pathCut === true };
    const named = paths.get(l.digest);
    if (named) return { text: named.path, path: true, cut: named.cut };
    const role = layerRole(l.mediaType);
    if (role === null) return null;
    const n = (seen.get(role) ?? 0) + 1;
    seen.set(role, n);
    return { text: n === 1 ? role : `${role} ${n}`, path: false, cut: false };
  });
}
