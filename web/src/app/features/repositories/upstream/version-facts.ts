import type { UpstreamVersion } from '../../../api/upstream-catalogue-api';
import { formatApproxSize, formatSize } from '../../packages/format-size';

/** What the column Size says of a version (remote-curation.md Q-CUR-305): one line, at most a quiet second, and what the hover explains. */
export interface SizeCell {
  readonly text: string;
  readonly under?: string;
  readonly tip?: string;
}

/**
 * The size of a version as its row shows it: exact, or "about" where somebody else rounded it (formats/ollama.md Q-OLL-73). A tag that
 * holds builds for different programs says what one client pulls and under it what a download into the cache stores, the builds together.
 * Null where the upstream tells none.
 */
export function sizeCell(v: UpstreamVersion): SizeCell | null {
  const builds = v.builds ?? [];
  if (builds.length > 1) {
    const sizes = builds.map((b) => b.size ?? 0);
    if (v.size && sizes.every((s) => s > 0)) {
      const each = builds.map((b) => `${formatWord(b.format)} ${formatSize(b.size!)}`.trim()).join(', ');
      return { text: sizeRange(Math.min(...sizes), Math.max(...sizes)), under: together(formatSize(v.size)), tip: buildsTip(each) };
    }
    if (v.sizeApprox) {
      const each = builds.map((b) => formatWord(b.format)).filter(Boolean).join(', ');
      return { text: formatApproxSize(v.sizeApprox), under: together(formatApproxSize(v.sizeApprox * builds.length)), tip: buildsTip(each) };
    }
  }
  if (v.size) return { text: formatSize(v.size) };
  if (v.sizeApprox) return { text: formatApproxSize(v.sizeApprox) };
  // npm's registry tells the unpacked size, not the tarball's (R-NPM-049): said as what it is (R-UI-221).
  if (v.unpackedSize) return { text: formatSize(v.unpackedSize), under: $localize`:@@upstream.size.unpacked:unpacked` };
  return null;
}

function together(size: string): string {
  return $localize`:@@upstream.size.together:together ${size}:size:`;
}

function buildsTip(each: string): string {
  return $localize`:@@upstream.size.builds-tip:${each}:builds:. A client pulls the one that fits its computer; a download into the cache stores all of them.`;
}

/** "17.1 – 18.2 GiB", the unit once where both have it; one size where both read the same. */
function sizeRange(min: number, max: number): string {
  const [from, to] = [formatSize(min), formatSize(max)];
  if (from === to) return to;
  const [number, unit] = from.split('\u00a0');
  return to.endsWith(`\u00a0${unit}`) ? `${number}\u00a0–\u00a0${to}` : `${from} – ${to}`;
}

/** The formats a version's builds have, each once, as its badges name them; empty where nothing told one. */
export function formatWords(v: UpstreamVersion): string[] {
  return [...new Set((v.builds ?? []).map((b) => formatWord(b.format)).filter(Boolean))];
}

/** The word a person knows for a model's format: MLX only for what Ollama's mlx runner runs (formats/ollama.md Q-OLL-74). */
function formatWord(format: string | undefined): string {
  switch (format) {
    case 'gguf':
      return 'GGUF';
    case 'mlx':
      return 'MLX';
    case 'safetensors':
      return 'Safetensors';
    default:
      return format ?? '';
  }
}

/** A model's facts in words: those every version listed agrees on, said once, and those a version says for itself. */
export interface ModelFacts {
  readonly shared: readonly string[];
  readonly of: (v: UpstreamVersion) => readonly string[];
}

/** The context window and the inputs of a model's tags (formats/ollama.md Q-OLL-73): once for the model where every tag listed agrees. */
export function modelFacts(versions: readonly UpstreamVersion[]): ModelFacts {
  const facts = [contextText, inputsText];
  const agreed = facts.map((fact) => new Set(versions.map(fact)).size === 1);
  const words = (v: UpstreamVersion, shared: boolean): string[] =>
    facts.flatMap((fact, i) => (agreed[i] === shared ? [fact(v)] : [])).filter((t): t is string => t !== null);
  const first = versions[0];
  return { shared: first ? words(first, true) : [], of: (v) => words(v, false) };
}

function contextText(v: UpstreamVersion): string | null {
  return v.contextWindow ? $localize`:@@upstream.model.context:Context window ${v.contextWindow}:size:\u00a0tokens` : null;
}

function inputsText(v: UpstreamVersion): string | null {
  return v.inputs?.length ? $localize`:@@upstream.model.inputs:Inputs: ${v.inputs.map(inputWord).join(', ')}:inputs:` : null;
}

function inputWord(input: string): string {
  switch (input) {
    case 'text':
      return $localize`:@@upstream.model.input.text:text`;
    case 'image':
      return $localize`:@@upstream.model.input.image:images`;
    case 'audio':
      return $localize`:@@upstream.model.input.audio:audio`;
    case 'video':
      return $localize`:@@upstream.model.input.video:video`;
    default:
      return input;
  }
}
