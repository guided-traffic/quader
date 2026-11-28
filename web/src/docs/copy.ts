/**
 * Adds a copy button to the label bar of every code block: it puts the block's text on the clipboard and says so for two
 * seconds. The elements are made with createElement and textContent only, which Trusted Types allows (the site's CSP requires
 * them for every script sink).
 */
export function wireCopyButtons(doc: Document, clipboard: Pick<Clipboard, 'writeText'> | undefined): void {
  if (!clipboard) return;
  for (const block of doc.querySelectorAll<HTMLElement>('.code-block')) {
    const head = block.querySelector('.code-head');
    const code = block.querySelector('code');
    if (!head || !code) continue;
    const button = doc.createElement('button');
    button.type = 'button';
    button.className = 'copy-button';
    const icon = doc.createElement('span');
    icon.className = 'icon';
    icon.setAttribute('aria-hidden', 'true');
    const label = doc.createElement('span');
    const show = (copied: boolean) => {
      icon.textContent = copied ? 'check' : 'content_copy';
      label.textContent = copied ? 'Copied' : 'Copy';
    };
    show(false);
    button.append(icon, label);
    button.addEventListener('click', () => {
      clipboard.writeText(code.textContent ?? '').then(
        () => {
          show(true);
          setTimeout(() => show(false), 2000);
        },
        () => show(false),
      );
    });
    head.append(button);
  }
}
