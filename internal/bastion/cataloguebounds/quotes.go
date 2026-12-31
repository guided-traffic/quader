package cataloguebounds

import "regexp"

// quotedRE matches the quoted places of the catalogue's documents by JSON pointer (R-BAS-107, Q-BAS-115920): the strings a page shows as
// a quotation of the package's own file. No format is named: a place is where its answer has the text.
//
//	a version's contents                     the scripts with their names and programs, a changelog, a copyright file
//	a version, a row of a list of versions   the names of what it runs; of its metadata a model's texts and parameters, a chart's
//	                                         values, a changelog, a license file, and an image's configuration
//	                                         but for its labels and its author: commands, user, paths, ports,
//	                                         environment and the steps of its build history
var quotedRE = regexp.MustCompile(`^/scripts/items/\d+/(?:name|interpreter|text)$|^/(?:changelog|copyright)/text$|` +
	`^(?:/items/\d+)?/(?:runs/\d+/names/\d+|metadata/(?:` +
	`texts/\d+/text|params/\d+/values/\d+|chartFiles/values|(?:changelog|license)/text|changelog/\d+/text|` +
	`configs/[^/]+/image/(?:(?:entrypoint|cmd|shell|onBuild|healthcheck/test|exposedPorts|volumes)/\d+|user|workingDir|stopSignal|` +
	`env/\d+/(?:name|value)|history/\d+/(?:createdBy|comment))))$`)

// QuotedText reports whether the string at a JSON pointer of a document is a quoted place. Such a text holds no link: the main
// installation's builder replaces its own origins in it by a mark, and a Bastion serves it as the catalogue has it. A README, a
// documentation page, a description, a label and an annotation are the author's prose and links, and none is one.
func QuotedText(pointer string) bool { return quotedRE.MatchString(pointer) }
