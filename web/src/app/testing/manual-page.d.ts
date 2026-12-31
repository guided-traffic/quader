// A page of the manual imported with the `text` loader of the Angular builder is its source as a string: a spec holds the web to a list
// the page is generated from (problem-messages.spec.ts, the problem codes).
declare module '*.md' {
  const text: string;
  export default text;
}
