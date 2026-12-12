import { ollamaPublicKey } from '../../api/testing/fakes-ollama';
import { seriousViolations } from '../../testing/axe';
import { renderScreen, text } from '../../testing/screen';
import { OllamaRemoteKeyBlock, remoteKeyWhere } from './ollama-remote-key';

describe("An Ollama remote's key (formats/ollama.md R-OLL-011)", () => {
  it("R-OLL-011 the block shows the remote's public key with its copy action and where it is added at registry.ollama.ai", async () => {
    const { root } = await renderScreen(OllamaRemoteKeyBlock, {
      inputs: { repository: 'web/ollama-remote', upstream: 'https://registry.ollama.ai/' },
    });
    expect(text(root.querySelector('code')!)).toBe(ollamaPublicKey('R', 'quader-remote'));
    expect(root.querySelector('quader-copy-button button')!.getAttribute('aria-label')).toBe('Copy public key');
    expect(root.querySelector('a')!.getAttribute('href')).toBe('https://ollama.com/settings/keys');
    // The fingerprint is a detail behind its button (R-UI-283), never on the line.
    expect(text(root)).not.toContain('SHA256:');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-OLL-011 the sentence names the place of each upstream: ollama.com, none at Hugging Face, the user settings of another Quader', () => {
    expect(remoteKeyWhere('https://registry.ollama.ai/').link).toBe('https://ollama.com/settings/keys');
    expect(remoteKeyWhere('https://huggingface.co/')).toEqual({ link: null, text: expect.stringContaining('does not take this key') });
    expect(remoteKeyWhere('https://ollama.quader.example.com/').text).toContain('User settings, Ollama keys');
  });
});
