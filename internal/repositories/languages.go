package repositories

import (
	"context"
	"encoding/json"
	"errors"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/environment"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/language/present"
	"tada/internal/runcontrol"
)

// GetCapabilities implements tadav1connect.RepositoryServiceHandler. integrations has
// counted the files. The levels are worked out here, so they are those of this version.
func (a API) GetCapabilities(ctx context.Context, req *connect.Request[tadav1.GetCapabilitiesRequest]) (*connect.Response[tadav1.GetCapabilitiesResponse], error) {
	row, err := db.New(a.Pool).GetRepositoryLanguages(ctx, req.Msg.Repository)
	if errors.Is(err, pgx.ErrNoRows) {
		err = runcontrol.ErrNoRepository
	}
	if err != nil {
		return nil, failure(err)
	}
	answer := &tadav1.GetCapabilitiesResponse{}
	if row.CommitSha.Valid {
		var files present.Files
		if err := json.Unmarshal(row.Files, &files); err != nil {
			return nil, failure(err)
		}
		answer = capabilities(files)
		answer.Commit, answer.CountedAt = row.CommitSha.String, timestamppb.New(row.CountedAt.Time)
	}
	if answer.RequiredChecks, err = requiredChecks(row.ProductHost, row.ProductName); err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(answer), nil
}

// requiredChecks are nil without an environment.
func requiredChecks(host, product string) (*tadav1.RequiredChecks, error) {
	spec, ok, err := environment.Of(host, product)
	if err != nil || !ok {
		return nil, err
	}
	checks, compared := spec.Uncovered()
	all := &tadav1.RequiredChecks{Compared: compared}
	for _, check := range checks {
		all.NotCovered = append(all.NotCovered, &tadav1.RequiredCheck{Name: check.Name, Missing: check.NotCovered})
	}
	return all, nil
}

func capabilities(files present.Files) *tadav1.GetCapabilitiesResponse {
	answer := &tadav1.GetCapabilitiesResponse{Files: int32(files.All)} //nolint:gosec // files of one repository
	for _, found := range files.Languages {
		l := &tadav1.LanguageCapabilities{Name: found.Name, Files: int32(found.Files), Endings: found.Endings} //nolint:gosec // as above
		for _, p := range languages.All {
			if p.Name != found.Name {
				continue
			}
			for _, c := range p.Capabilities() {
				l.Capabilities = append(l.Capabilities, &tadav1.Capability{Ability: string(c.Ability), Title: c.Title, Level: string(c.Level), Means: c.Means, Work: c.Work})
			}
		}
		if len(l.Capabilities) > 0 { // another version of tada can have had another provider
			answer.Languages = append(answer.Languages, l)
		}
	}
	for _, other := range files.Others {
		answer.Others = append(answer.Others, &tadav1.FileEnding{Ending: other.Ending, Files: int32(other.Files)}) //nolint:gosec // as above
	}
	if len(answer.Others) > 0 {
		answer.OthersMean = language.Unknown
	}
	return answer
}
