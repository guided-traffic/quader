/**
 * The navigation drawer of a narrow window (below 1,024 px): the header's button opens and closes it, Escape and a chosen link
 * close it. The class nav-open on the body shows it (docs.scss).
 */
export function wireNav(doc: Document): void {
  const button = doc.querySelector<HTMLButtonElement>('.nav-toggle');
  const nav = doc.getElementById('docs-nav');
  if (!button || !nav) return;
  const set = (open: boolean) => {
    doc.body.classList.toggle('nav-open', open);
    button.setAttribute('aria-expanded', String(open));
  };
  button.addEventListener('click', () => set(!doc.body.classList.contains('nav-open')));
  doc.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && doc.body.classList.contains('nav-open')) {
      set(false);
      button.focus();
    }
  });
  nav.addEventListener('click', (e) => {
    if ((e.target as Element | null)?.closest('a')) set(false);
  });
}
