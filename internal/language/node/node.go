// Package node is the provider for JavaScript and TypeScript, on Node and others.
package node

import (
	"regexp"

	"tada/internal/language"
)

// system is the name of the registry for deps.dev.
const system = "npm"

// Provider for Node. Its tools write JUnit, and nothing here reads its tests.
var Provider = &language.Provider{
	Name:    "Node",
	Words:   []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".vue", ".svelte", "javascript", "typescript", "nodejs", "npm", "pnpm", "yarn", "bun", "deno", "jest", "vitest", "eslint", "playwright"},
	Sandbox: setup,
	Packages: &language.Packages{
		System: system, Title: "npm",
		Names: regexp.MustCompile(`^(@[A-Za-z0-9._~-]+/)?[A-Za-z0-9_~][A-Za-z0-9._~-]*$`),
		Files: map[string]language.File{
			"package.json":        {Read: packageJSON},
			"package-lock.json":   {Read: packageLock, Lock: true},
			"npm-shrinkwrap.json": {Read: packageLock, Lock: true},
			"pnpm-lock.yaml":      {Read: pnpmLock, Lock: true},

			"yarn.lock": {Lock: true}, "bun.lock": {Lock: true}, "bun.lockb": {Lock: true}, "deno.lock": {},
		},
		Older: func(day string) (string, string) { return "npm install --before=" + day, "" },
	},
	Steering: []string{
		"package.json", "package-lock.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", "tsconfig*.json", "vite.config.*",
	},
	Installed: []string{"node_modules"},
	Written: []string{
		"package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "deno.lock",
	},
	Protected: []string{
		".npmrc", ".yarnrc.yml", ".pnpmfile.cjs",
		"jest.config.*", "vitest.config.*", "vitest.workspace.*", "playwright.config.*", ".eslintrc*", "eslint.config.*",
	},
	Cryptography: []*regexp.Regexp{
		regexp.MustCompile(`(from|require\(|import\(?)\s*["'](node:)?(crypto|bcrypt(js)?|argon2|jsonwebtoken|jose|passport|libsodium[\w-]*)["']`),
	},
	Hosts: []string{"npm.pkg.github.com", "jsr.io"},
}

// The caches are named, because an agent has another home directory. These are
// the places that the tools choose by themselves with this one.
func setup(place language.Place) language.Setup {
	env := map[string]string{"npm_config_cache": place.Home + "/.npm", "npm_config_store_dir": place.Home + "/.local/share/pnpm/store"}
	if !place.Mirror {
		env["npm_config_offline"] = "true"
	}
	return language.Setup{Env: env}
}
