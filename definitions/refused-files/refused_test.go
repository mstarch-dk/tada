package refusedfiles

import (
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
)

func TestParse(t *testing.T) {
	for _, content := range []string{"R6: {paths: [x]}", "R7: {paths: [x]}", "R1: {}", "R1: {paths: ['']}", "R1: {lines: ['(']}", "R1: {files: [x]}"} {
		_, err := parse([]byte(content))
		require.Error(t, err, content)
	}
	pilot, err := For("market-radar")
	require.NoError(t, err)
	common, err := For("other")
	require.NoError(t, err)
	require.Greater(t, len(pilot["R1"].Expressions), len(common["R1"].Expressions))
	_, err = For("")
	require.NoError(t, err, "a repository without a name on GitHub")
}

func TestMessage(t *testing.T) {
	for id := range messages {
		require.NotContains(t, Message(id, "a.sql"), "{paths}")
		request := Message(id, "")
		require.NotContains(t, request, "Affected files", "nobody knows them yet")
		require.Regexp(t, `^tada did not take this task\. .*What you can do: .* Nothing was changed in your repository\.$`, request)
	}
	require.Contains(t, Message("R1", "a.sql"), "existing data. Affected files: a.sql. What")
}

// TestSharpquill has files of the repository, and lines as they are there.
func TestSharpquill(t *testing.T) {
	refused, err := For("sharpquill")
	require.NoError(t, err)
	by := func(path, line string) (ids []string) {
		for _, id := range inFiles {
			if slices.ContainsFunc(refused[id].Paths, func(p string) bool { return protectedpaths.Match(p, path) }) ||
				slices.ContainsFunc(refused[id].Expressions, func(e *regexp.Regexp) bool { return e.MatchString(line) }) {
				ids = append(ids, id)
			}
		}
		return ids
	}
	for path, id := range map[string]string{
		"src/backend/migrations/migrations.csproj":                                           "R1",
		"src/backend/migrations/SharpQuillDbContextFactory.cs":                               "R1",
		"src/backend/db-init/Program.cs":                                                     "R1",
		"docker/api/Dockerfile.prod":                                                         "R2",
		"deploy/Caddyfile.example":                                                           "R2",
		"src/frontend/web/app/assets/css/theme.css":                                          "R4",
		"src/frontend/themes/index.ts":                                                       "R4",
		"src/frontend/admin/tailwind.config.ts":                                              "R4",
		"src/frontend/web/public/favicon.svg":                                                "R4",
		"src/backend/api/Infrastructure/Auth/ArticleOwnershipHandler.cs":                     "R5",
		"src/backend/api/Controllers/Admin/AuthController.cs":                                "R5",
		"src/backend/api/Controllers/V1/WebsiteAuthController.cs":                            "R5",
		"src/backend/application/WebsiteUsers/Repositories/WebsiteRefreshTokenRepository.cs": "R5",
		"src/backend/application/LinkPreviews/Services/PublicAddressHttpHandler.cs":          "R5",
		"src/backend/core/Auth/TokenHasher.cs":                                               "R5",
		"src/frontend/admin/app/middleware/auth.ts":                                          "R5",
		"src/frontend/web/app/composables/useWebsiteAuth.ts":                                 "R5",
		"src/frontend/layers/shared/app/utils/sanitizeHtml.ts":                               "R5",
	} {
		require.Equal(t, []string{id}, by(path, ""), path)
	}
	for _, line := range []string{"[Authorize(Policy = AuthPolicies.AdminRole)]", "    [EnableRateLimiting(\"auth\")]", "app.UseAuthentication();"} {
		require.Equal(t, []string{"R5"}, by("src/backend/api/Controllers/Admin/TagsController.cs", line), line)
	}
	for _, path := range []string{
		"src/backend/api/Controllers/Admin/TagsController.cs", "src/backend/application/Articles/Services/LayoutComposer.cs",
		"src/backend/api.Tests/Controllers/AuthControllerTests.cs", "src/frontend/web/app/pages/[slug].vue",
		"src/frontend/layers/shared/app/blocks/registry.ts", "src/frontend/admin/app/composables/useAdminSections.ts",
	} {
		require.Empty(t, by(path, "var articles = await _repository.GetAllAsync();"), path)
	}
}
