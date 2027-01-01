// R-REPO-048: the upload dialog of every format says when its package stands in front of a remote repository's: a component of a file
// `…-upload-dialog.ts` holds <quader-uploads-in-front />, the one notice that reads what the answers said (src/app/shared/in-front.ts).
// Run by check-rules.mjs over src, tested by lint-rules.test.mjs.

/**
 * Whether the file is an upload dialog of a format without the notice.
 * @param {string} file the file's path
 * @param {string} text its source
 * @returns {boolean}
 */
export function uploadWithoutNotice(file, text) {
  return /-upload-dialog\.ts$/.test(file) && !/<quader-uploads-in-front\s*\/>/.test(text);
}
