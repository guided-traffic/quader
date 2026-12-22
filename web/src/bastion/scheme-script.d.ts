// The script of the page's head as text (`import text from './public/scheme.js' with { loader: 'text' }`), for bastion.spec.ts alone, which
// runs it as the browser does.
declare module '*/scheme.js' {
  const text: string;
  export default text;
}
