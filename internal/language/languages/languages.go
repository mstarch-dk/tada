// Package languages lists what tada knows about each ecosystem.
package languages

import (
	"slices"

	"tada/internal/language"
	"tada/internal/language/dotnet"
	"tada/internal/language/golang"
	"tada/internal/language/node"
	"tada/internal/language/python"
	"tada/internal/language/unread"
)

// All providers. Those that read something come first.
var All = language.Set(slices.Concat([]*language.Provider{golang.Provider, node.Provider, python.Provider, dotnet.Provider}, unread.Providers))
