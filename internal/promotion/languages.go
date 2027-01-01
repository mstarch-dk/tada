package promotion

import (
	"context"
	"encoding/json"
	"log"

	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/language/languages"
	"tada/internal/language/present"
)

// countLanguages stores which languages main has, for people to read: only this
// service has the files of each repository. It never stops a round.
func (k *Keeper) countLanguages(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone, main string) {
	if k.counted[repository.ID] == main {
		return
	}
	if err := storeLanguages(ctx, db.New(k.Pool), repository.ID, clone, main); err != nil {
		log.Printf("languages of %s: %v", repository.ProductName, err)
		return
	}
	if k.counted == nil {
		k.counted = map[pgtype.UUID]string{}
	}
	k.counted[repository.ID] = main
}

func storeLanguages(ctx context.Context, q *db.Queries, repository pgtype.UUID, clone *gitclone.Clone, main string) error {
	files, err := clone.List(ctx, main)
	if err != nil {
		return err
	}
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = file.Path
	}
	counted, err := json.Marshal(present.Count(languages.All, names))
	if err != nil {
		return err
	}
	return q.SetRepositoryLanguages(ctx, db.SetRepositoryLanguagesParams{RepositoryID: repository, CommitSha: main, Files: counted})
}
