/*
 * A model's facts, the block every format that holds models shows the same way (api-and-ui.md R-UI-287, Q-UI-2001): the format lists
 * them in `metadata.modelFacts` as a key and the model's own text, in the order the page shows them; the first four (`plain`) stand in
 * the facts line beside the size, every other in the tab Details. The block reads no packaging: a key it does not know is shown by the
 * key itself, a fact the model does not name is not in the list. The facts are content of the model's config, so a reader who may not
 * read it gets none (formats/oci.md R-OCI-048, Q-OCI-273). Pure functions, so the rules are tested without a screen.
 */

/** One fact of a model as the page shows it. */
export interface ModelFact {
  readonly key: string;
  readonly label: string;
  readonly value: string;
  /** The value is a count the page writes with the reader's digit grouping (a context size). */
  readonly numeric: boolean;
  /** The value is a time the page writes in the reader's words (when the model was created). */
  readonly time: boolean;
  /**
   * The text the facts line shows: the value, except where a bare value would be misread. A parameter count stands with its word
   * ("744B parameters"), never alone, where it could be read as a size in bytes (R-UI-287).
   */
  readonly line: string;
  /** The facts line's text names the fact itself, so the label is not said before it. */
  readonly lineNamed: boolean;
}

/** A model's facts: the plain path's (at most four) and the rest, for Details. */
export interface ModelFacts {
  readonly plain: readonly ModelFact[];
  readonly details: readonly ModelFact[];
}

/** The most facts the plain path shows (Q-UI-2001). */
export const PLAIN_FACTS = 4;

function label(key: string): string {
  switch (key) {
    case 'parameters':
      return $localize`:@@pkg.model.fact.parameters:Parameters`;
    case 'quantization':
      return $localize`:@@pkg.model.fact.quantization:Quantization`;
    case 'format':
      return $localize`:@@pkg.model.fact.format:Format`;
    case 'architecture':
      return $localize`:@@pkg.model.fact.architecture:Architecture`;
    case 'contextSize':
      return $localize`:@@pkg.model.fact.context-size:Context size`;
    case 'precision':
      return $localize`:@@pkg.model.fact.precision:Precision`;
    case 'inputTypes':
      return $localize`:@@pkg.model.fact.input-types:Input`;
    case 'outputTypes':
      return $localize`:@@pkg.model.fact.output-types:Output`;
    case 'toolUsage':
      return $localize`:@@pkg.model.fact.tool-usage:Tool use`;
    case 'reasoning':
      return $localize`:@@pkg.model.fact.reasoning:Reasoning`;
    case 'languages':
      return $localize`:@@pkg.model.fact.languages:Languages`;
    case 'name':
      return $localize`:@@pkg.model.fact.name:Name`;
    case 'family':
      return $localize`:@@pkg.model.fact.family:Family`;
    case 'version':
      return $localize`:@@pkg.model.fact.version:Version`;
    case 'vendor':
      return $localize`:@@pkg.model.fact.vendor:Vendor`;
    case 'created':
      return $localize`:@@pkg.model.fact.created:Created`;
    // An Ollama model's config (formats/ollama.md R-OLL-018): what the model can do, its families and the Ollama it needs.
    case 'capabilities':
      return $localize`:@@pkg.model.fact.capabilities:Capabilities`;
    case 'families':
      return $localize`:@@pkg.model.fact.families:Families`;
    case 'requires':
      return $localize`:@@pkg.model.fact.requires:Minimum Ollama version`;
  }
  return key;
}

/** The keys the block names in the reader's words; a key not here is shown as it is (`model-facts.spec.ts` holds the list). */
export const LABELED_FACTS = [
  'parameters',
  'quantization',
  'format',
  'architecture',
  'contextSize',
  'precision',
  'inputTypes',
  'outputTypes',
  'toolUsage',
  'reasoning',
  'languages',
  'name',
  'family',
  'version',
  'vendor',
  'created',
  'capabilities',
  'families',
  'requires',
] as const;

/** The formats of weights written as their makers write them: `gguf` is GGUF. */
const UPPER_FORMATS = new Set(['gguf', 'dduf', 'onnx', 'ggml']);

function value(key: string, v: string): string {
  if (key === 'format' && UPPER_FORMATS.has(v.toLowerCase())) return v.toUpperCase();
  if (v === 'true' && (key === 'toolUsage' || key === 'reasoning')) return $localize`:@@pkg.model.fact.yes:Yes`;
  if (v === 'false' && (key === 'toolUsage' || key === 'reasoning')) return $localize`:@@pkg.model.fact.no:No`;
  return v;
}

/** The facts line's text of a fact: a parameter count with its word, every other value as it is. */
function line(key: string, v: string): string {
  if (key === 'parameters') return $localize`:@@pkg.model.fact.parameters-count:${v}:count:\u00a0parameters`;
  return v;
}

/**
 * The facts of a version's metadata (`modelFacts`); null where it lists none: no model, or a reader who may not read its config. The
 * plain path takes the facts the format marks `plain`, at most four, in their order; Details the rest.
 */
export function modelFactsOf(metadata: Readonly<Record<string, unknown>> | undefined): ModelFacts | null {
  const raw = metadata?.['modelFacts'];
  if (!Array.isArray(raw)) return null;
  const plain: ModelFact[] = [];
  const details: ModelFact[] = [];
  for (const e of raw as unknown[]) {
    if (typeof e !== 'object' || e === null) continue;
    const r = e as Record<string, unknown>;
    const key = typeof r['key'] === 'string' ? r['key'] : '';
    const v = typeof r['value'] === 'string' ? r['value'].trim() : '';
    if (key === '' || v === '') continue;
    const shown = value(key, v);
    const fact: ModelFact = {
      key,
      label: label(key),
      value: shown,
      line: line(key, shown),
      lineNamed: key === 'parameters',
      numeric: key === 'contextSize' && /^\d+$/.test(v),
      time: key === 'created' && !Number.isNaN(Date.parse(v)),
    };
    if (r['plain'] === true && plain.length < PLAIN_FACTS) plain.push(fact);
    else details.push(fact);
  }
  return plain.length + details.length === 0 ? null : { plain, details };
}
