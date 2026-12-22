// Shows the visitor's own mode before the first paint (api-and-ui.md R-UI-227): the page's policy runs no inline script, so this file
// stands in the head and holds the first paint for its few bytes. The application takes over from it (data/scheme.ts).
try {
  const scheme = localStorage.getItem('quader.scheme');
  if (scheme === 'light' || scheme === 'dark') document.documentElement.setAttribute('data-scheme', scheme);
} catch {
  // Storage is blocked: the system decides.
}
