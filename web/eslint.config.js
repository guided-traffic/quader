// @ts-check
const eslint = require('@eslint/js');
const { defineConfig, globalIgnores } = require('eslint/config');
const tseslint = require('typescript-eslint');
const angular = require('angular-eslint');

// R-UI-046 lint rules: no subscribe( in components, no NgZone, no bypassSecurityTrust*, no direct
// localStorage access outside the storage wrapper (src/app/core/storage.ts, added with the first
// use of browser storage).
const restrictedSyntax = [
  {
    selector: "CallExpression[callee.property.name='subscribe']",
    message: 'R-UI-046: no subscribe(). Convert with toSignal at the edge.',
  },
  {
    selector: "MemberExpression[property.name=/^bypassSecurityTrust/]",
    message: 'R-UI-046 / R-UI-001: bypassSecurityTrust* is banned.',
  },
  {
    selector: "Identifier[name=/^(localStorage|sessionStorage)$/]",
    message: 'R-UI-046: browser storage only through the storage wrapper.',
  },
  {
    // A quantified run of one kind of character at the end that is not anchored at its start (/\/+$/, /\s+$/) is tried from every
    // position of a run that does not end the text, in time quadratic in the run's length: text a publisher writes can hold a
    // reader's page that way. A run of any character (/#.*$/) matches from its first position and is left alone.
    selector: "Literal[regex.pattern=/(^|\\|)(?!\\^|\\(\\?<)[^|)]*[^.|)][+*]\\$(\\||$)/]",
    message:
      'R-UI-001: a trailing run that is not anchored at its start is quadratic. Anchor it with a lookbehind, as (?<!\\/)\\/+$.',
  },
];

module.exports = defineConfig([
  globalIgnores(['dist/**', '.angular/**', 'coverage/**', 'node_modules/**', 'src/app/api/generated/**']),
  {
    files: ['src/**/*.ts'],
    extends: [
      eslint.configs.recommended,
      tseslint.configs.recommended,
      tseslint.configs.stylistic,
      angular.configs.tsRecommended,
    ],
    processor: angular.processInlineTemplates,
    rules: {
      '@angular-eslint/directive-selector': [
        'error',
        { type: 'attribute', prefix: 'quader', style: 'camelCase' },
      ],
      '@angular-eslint/component-selector': [
        'error',
        { type: 'element', prefix: 'quader', style: 'kebab-case' },
      ],
      'no-restricted-syntax': ['error', ...restrictedSyntax],
      'no-restricted-imports': [
        'error',
        {
          paths: [
            { name: '@angular/core', importNames: ['NgZone'], message: 'R-UI-046: the app is zoneless.' },
          ],
        },
      ],
    },
  },
  {
    files: ['src/app/core/storage.ts'],
    rules: { 'no-restricted-syntax': 'off' },
  },
  {
    // The documentation site's script (src/docs, R-UI-050) is no part of the application: it keeps the reader's colour scheme in
    // the browser's storage itself, where the application has its storage wrapper.
    files: ['src/docs/main.ts'],
    rules: { 'no-restricted-syntax': 'off' },
  },
  {
    files: ['src/**/*.html'],
    extends: [angular.configs.templateRecommended, angular.configs.templateAccessibility],
    rules: {},
  },
  {
    files: ['scripts/**/*.mjs', 'eslint.config.js'],
    extends: [eslint.configs.recommended],
    languageOptions: { globals: { process: 'readonly', URL: 'readonly', console: 'readonly', require: 'readonly', module: 'readonly' } },
  },
]);
