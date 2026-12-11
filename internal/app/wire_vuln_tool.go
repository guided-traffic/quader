package app

import (
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/vuln"
)

// The image scanning's tool (vulnerability-scanning.md R-VULN-057): one per installation, vulnerabilities.images.scanner.tool. Every name an
// operator, an auditor or a user reads of the scanner unit is the active tool's (CLAUDE.md "a unit that runs a tool carries the tool's
// name", Q-HA-372): the unit and its listener label vuln-scanner-<tool>, the log field component, the readiness check
// vulnScanner<Tool>, the actor system:vuln-scanner-<tool> and the replica list's kind.

// imageTool is the installation's tool: grype or trivy.
func (a *App) imageTool() string { return imageToolOf(a.cfg) }

// imageToolOf is the tool a configuration names; an unset one, of a configuration not built by config.Load, is the default grype.
func imageToolOf(cfg *config.Config) string {
	if cfg == nil || cfg.Vulnerabilities.Images.Scanner.Tool == "" {
		return config.ScannerToolGrype
	}
	return cfg.Vulnerabilities.Images.Scanner.Tool
}

// vulnScannerUnit is the unit of the tool: vuln-scanner-trivy or vuln-scanner-grype.
func vulnScannerUnit(tool string) string { return vuln.UnitScanner(tool) }

// vulnScannerCheck is the readiness check of the tool's unit, its name in camel case: vulnScannerTrivy or vulnScannerGrype.
func vulnScannerCheck(tool string) string {
	if tool == config.ScannerToolGrype {
		return checkVulnScannerGrype
	}
	return checkVulnScannerTrivy
}

// vulnScannerToolName is the tool as the replica list writes it.
func vulnScannerToolName(tool string) string {
	if tool == config.ScannerToolGrype {
		return "Grype"
	}
	return "Trivy"
}
